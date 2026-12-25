import scar from 'scar';
import config from '../../../../src/js/lib/config.js';
import settings from '../../../../src/js/lib/core/settings.js';
import server from '../../../../src/js/lib/server.js';

const {test, assert} = scar;
const win = global.window;

// jsdom has none, it is the label of the root folder
Reflect.defineProperty(win.document, 'domain', {value: 'localhost'});
// the modules read the configuration when they are loaded
Object.assign(config, {
    setup: {PUBLIC_HREF: '/_vitrine/public/', ASSET_VERSION: 'test', IMAGES_VERSION: 'images', ROOT_HREF: '/'},
    options: {...config.options}
});
const {default: event} = await import('../../../../src/js/lib/core/event.js');
const {default: location} = await import('../../../../src/js/lib/core/location.js');
const {default: Item} = await import('../../../../src/js/lib/model/item.js');

const changed = [];
const refreshed = [];
event.sub('location.changed', item => changed.push(item.absHref));
event.sub('location.refreshed', (item, added, removed) => refreshed.push([item.absHref, added.length, removed.length].join()));

// Runs a test with a server that answers when it is told to.
const withServer = async fn => {
    const {request} = server;
    const open = [];
    server.request = query => new Promise(resolve => open.push({query, resolve}));
    changed.length = 0;
    refreshed.length = 0;
    const answer = async (href, names, more = {}) => {
        const idx = open.findIndex(({query}) => query.items.href === href);
        const [{query, resolve}] = open.splice(idx, 1);
        resolve({items: names.map(name => ({href: href + name, time: 1, size: 1})), ...more});
        await new Promise(done => setTimeout(done));
        return query;
    };
    try {
        await fn(answer);
    } finally {
        server.request = request;
        win.history.replaceState(null, '', '/');
    }
};
const names = href => Object.values(Item.get(href).content).map(item => item.label).join();

test('core.location keeps a late answer in its folder', () => withServer(async answer => {
    location.setLocation('/late/');
    location.setLocation('/quick/');
    await answer('/quick/', ['c', 'd']);
    await answer('/late/', ['a', 'b']);
    assert.equal(changed.join(), '/quick/', 'only the last one is shown');
    assert.equal(names('/quick/'), 'c,d');
    assert.equal(names('/late/'), 'a,b');

    location.refresh();
    await answer('/quick/', ['c', 'd']);
    assert.equal(refreshed.join(), '/quick/,0,0', 'nothing is added again');
}));

test('core.location gets the custom header with the items', () => withServer(async answer => {
    const before = settings.custom;
    const custom = text => ({custom: {header: {content: text, type: 'html'}, footer: {content: null, type: null}}});
    try {
        settings.custom = {enabled: true};
        location.setLocation('/one/');
        location.setLocation('/two/');
        const query = await answer('/two/', ['a'], custom('two'));
        assert.equal(query.custom, '/two/');
        await answer('/one/', ['a'], custom('one'));
        assert.equal(Item.get('/two/').custom.header.content, 'two', 'the header of its own folder');
        assert.equal(Item.get('/one/').custom.header.content, 'one');

        location.refresh();
        assert.equal((await answer('/two/', ['a'])).custom, undefined, 'not with an automatic refresh');
        assert.equal(Item.get('/two/').custom.header.content, 'two');

        location.setLocation('/two/');
        assert.equal((await answer('/two/', ['a'], custom('new'))).custom, '/two/', 'again with the next visit');
        assert.equal(Item.get('/two/').custom.header.content, 'new');

        settings.custom = {enabled: false};
        location.setLocation('/three/');
        assert.equal((await answer('/three/', ['a'])).custom, undefined);
    } finally {
        settings.custom = before;
    }
}));
