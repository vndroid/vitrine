import scar from 'scar';
import config from '../../../../src/js/lib/config.js';
import server from '../../../../src/js/lib/server.js';
import util from '../../../../src/js/lib/util/index.js';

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
const {default: notification} = await import('../../../../src/js/lib/view/notification.js');

const changed = [];
const refreshed = [];
event.sub('location.changed', item => changed.push(item.absHref));
event.sub('location.refreshed', item => refreshed.push([item.absHref, item.isOutdated].join()));

// Runs a test with a server that answers when it is told to.
const withServer = async fn => {
    const {request} = server;
    const open = [];
    // the listing of a folder, or an answer without one
    const listing = (href, names, more) => names ? {
        items: [{href, time: 1, size: null, managed: true, fetched: true}, ...names.map(name => ({href: href + name, time: 1, size: 1}))],
        ...more
    } : more;
    server.request = query => new Promise(resolve => open.push({query, resolve}));
    changed.length = 0;
    refreshed.length = 0;
    // the oldest request for the folder, or the last one
    const answer = async (href, names, {isLast = false, ...more} = {}) => {
        const requests = open.filter(({query}) => query.items.href === href);
        const {query, resolve} = requests[isLast ? requests.length - 1 : 0];
        open.splice(open.findIndex(e => e.query === query), 1);
        resolve(listing(href, names, more));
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
    assert.equal(refreshed.join(), '/quick/,false');
}));

test('core.location ignores an answer when there was a later request for the folder', () => withServer(async answer => {
    location.setLocation('/twice/');
    location.setLocation('/between/');
    await answer('/between/', []);
    location.setLocation('/twice/');
    await answer('/twice/', ['current.txt'], {isLast: true});
    assert.equal(names('/twice/'), 'current.txt');
    await answer('/twice/', ['earlier.txt']);
    assert.equal(names('/twice/'), 'current.txt', 'the first answer is older');
    assert.equal(changed.join(), '/between/,/twice/', 'and changes nothing on the screen');

    location.refresh();
    location.refresh();
    await answer('/twice/', ['a']);
    assert.deepEqual([names('/twice/'), refreshed.length], ['current.txt', 0]);
    await answer('/twice/', ['b']);
    assert.deepEqual([names('/twice/'), refreshed.length], ['b', 1]);
}));

test('core.location keeps what it knows without a listing', () => withServer(async answer => {
    const folder = '/failing/';
    location.setLocation(folder);
    await answer(folder, null, {err: new SyntaxError('no JSON'), txt: '<h1>Bad Gateway</h1>'});
    assert.equal(changed.join(), folder, 'the folder is shown');
    assert.deepEqual([Item.get(folder).isOutdated, !!Item.get(folder).isLoaded], [true, false]);

    location.setLocation(folder);
    await answer(folder, ['photo.txt']);
    assert.deepEqual([Item.get(folder).isOutdated, Item.get(folder).isLoaded], [false, true], 'the next try');
    for (const more of [{err: 'ERR_FAILED'}, {items: null}, {items: {}}]) {
        location.refresh();
        await answer(folder, null, more);
        assert.deepEqual([names(folder), Item.get(folder).isOutdated], ['photo.txt', true]);
    }
    assert.equal(refreshed.length, 3, 'the next automatic refresh waits for this');
    location.refresh();
    await answer(folder, []);
    assert.deepEqual([names(folder), Item.get(folder).isOutdated], ['', false], 'an empty folder is an answer');

    assert.equal(Item.get(folder).isMissing, false);
    location.refresh();
    await answer(folder, null, {items: []});
    assert.equal(Item.get(folder).isMissing, true, 'an answer without the folder');
    location.refresh();
    await answer(folder, null, {err: new SyntaxError('no JSON'), txt: ''});
    assert.deepEqual([Item.get(folder).isMissing, Item.get(folder).isOutdated], [false, true], 'nobody knows');
}));

test('core.location updates the folders above, too', () => withServer(async answer => {
    const folder = (href, fetched) => ({href, time: 1, size: null, managed: true, fetched});
    const answerWith = (...folders) => answer('/up/sub/', null, {items: folders});
    location.setLocation('/up/sub/');
    await answerWith(folder('/up/', true), folder('/up/sub/', true), folder('/up/other/', false), folder('/up/sub/x/', false));
    assert.deepEqual([names('/up/'), names('/up/sub/')], ['sub,other', 'x']);
    location.refresh();
    await answerWith(folder('/up/', true), folder('/up/sub/', true), folder('/up/new/', false));
    assert.deepEqual([names('/up/'), names('/up/sub/')], ['sub,new', '']);
    location.refresh();
    await answerWith(folder('/up/', false), folder('/up/sub/', true));
    assert.equal(names('/up/'), 'sub,new', 'not without its content in the answer');
}));

test('core.location shows that it is loading only while it is', () => withServer(async answer => {
    const {set} = notification;
    let shown = null;
    notification.set = text => {
        shown = text;
    };
    location.setLocation('/known/');
    assert.equal(shown, 'loading...');
    await answer('/known/', []);
    assert.equal(shown, undefined);
    location.setLocation('/slow/');
    assert.equal(shown, 'loading...');
    location.setLocation('/known/');
    assert.equal(shown, undefined, 'it is shown from the memory');
    await answer('/slow/', []);
    notification.set = set;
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

test('core.location leaves clicks with a modifier to the browser', () => withServer(async answer => {
    const folder = Item.get({href: '/linked/', time: 1, size: null, managed: true, fetched: false});
    const $link = util.dom('<a></a>').appTo('body');
    location.setLink($link, folder);
    let isPrevented = null;
    $link.on('click', ev => {
        isPrevented = ev.defaultPrevented;
        ev.preventDefault(); // jsdom can't open it
    });
    const click = more => {
        $link[0].dispatchEvent(new win.MouseEvent('click', {bubbles: true, cancelable: true, ...more}));
        return isPrevented;
    };
    for (const key of ['ctrlKey', 'metaKey', 'shiftKey', 'altKey']) {
        assert.equal(click({[key]: true}), false, key);
    }
    assert.notEqual(location.getAbsHref(), '/linked/');
    assert.equal(click({}), true);
    await answer('/linked/', []);
    assert.equal(changed.join(), '/linked/');
    $link.rm();
}));

// uses the location with the configuration from above
await import('../ext/previewHistory.js');
await import('../ext/checksumList.js');
await import('../ext/subtitles.js');
