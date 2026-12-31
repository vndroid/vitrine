import scar from 'scar';
import config from '../../../../src/js/lib/config.js';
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

test('core.location tells the server which requests are visits', () => withServer(async answer => {
    location.setLocation('/visit/');
    assert.equal((await answer('/visit/', ['a'])).visit, true, 'a folder for the first time');
    location.setLocation('/other/');
    await answer('/other/', []);
    location.setLocation('/visit/');
    assert.equal((await answer('/visit/', ['a'])).visit, true, 'and again, it is shown from the memory');
    location.refresh();
    assert.equal((await answer('/visit/', ['a'])).visit, false, 'automatic refresh');
}));

test('core.location finds the folder of every way to write its address', () => withServer(async answer => {
    const origin = win.location.origin;
    for (const [url, href] of [
        ['/docs/', '/docs/'],
        ['/docs/index.html', '/docs/'],
        ['/docs/?ref=photos/2026', '/docs/'],
        ['/docs/?a=http://x.example/y/z', '/docs/'],
        ['/docs/#a/b', '/docs/'],
        ['/%64oc%73/', '/docs/'],
        ['//docs///sub/', '/docs/sub/'],
        ['/a/../docs/', '/docs/'],
        ['/%e6%96%87/', '/%E6%96%87/'],
        ['/文/', '/%E6%96%87/'],
        ['/%7Ea%2Db%5F%2e1/', '/~a-b_.1/'],
        ['/a b%20c/', '/a%20b%20c/'],
        ['/!$&\'()*+,:;=@[]|^`"<>{}/', '/%21%24%26%27%28%29%2A%2B%2C%3A%3B%3D%40%5B%5D%7C%5E%60%22%3C%3E%7B%7D/'],
        ['/100%25%3f%23/', '/100%25%3F%23/'],
        ['/%ff%2f/', '/%FF%2F/'] // no UTF-8, and a slash in a name
    ]) {
        location.setLocation('/');
        location.setLocation(origin + url);
        assert.equal(location.getAbsHref(), href, url);
        assert.equal(win.location.pathname, href, 'also in the address bar');
        assert.equal(Item.get(href), location.getItem());
    }
    await answer('/', []);
}));

test('model.item only takes a folder as fetched when the server says so', async () => {
    const {request} = server;
    const folder = Item.get('/many/');
    let counted = 0;
    folder.content = new Proxy(folder.content, {ownKeys(content) {
        counted += 1;
        return Reflect.ownKeys(content);
    }});
    for (let i = 0; i < 20; i += 1) {
        Item.get('/many/' + i); // these can come from a search
    }
    assert.ok(!folder.isContentFetched);
    assert.equal(counted, 0, 'to look at all of them for each takes seconds in large folders');

    server.request = async () => null;
    await folder.fetchContent();
    assert.ok(!folder.isContentFetched, 'no answer');
    server.request = async () => ({items: [{href: '/many/', managed: true, fetched: true}, {href: '/many/sub/', managed: true, fetched: false}]});
    await folder.fetchContent();
    assert.deepEqual([folder.isContentFetched, folder.getSubfolders().map(item => item.label)], [true, ['sub']]);
    server.request = request;
    Item.remove('/many/');
});

// uses the location with the configuration from above
await import('../ext/previewHistory.js');
await import('../ext/checksumList.js');
await import('../ext/subtitles.js');

// uses the location with the configuration from above
await import('../ext/previewHistory.js');
await import('../ext/checksumList.js');
await import('../ext/subtitles.js');
