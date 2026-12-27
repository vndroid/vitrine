import scar from 'scar';
import event from '../../../../src/js/lib/core/event.js';
import location from '../../../../src/js/lib/core/location.js';
import server from '../../../../src/js/lib/server.js';
import previewHistory from '../../../../src/js/lib/ext/preview/history.js';

const {test, assert} = scar;
const win = global.window;
const {history} = win;
const wait = () => new Promise(resolve => setTimeout(resolve, 30));
const isPreview = () => !!history.state && history.state.isPreview === true;
const back = () => {
    history.back();
    return wait();
};

let closed = 0;
// like the one of the preview
const close = () => {
    closed += 1;
    previewHistory.leave();
};

// Runs a test in a folder, where nothing has been closed yet.
const inFolder = async (absHref, fn) => {
    const {request} = server;
    server.request = async () => ({items: []});
    location.setLocation(absHref);
    await wait();
    closed = 0;
    try {
        await fn();
        assert.equal(win.location.pathname, absHref, 'the folder is not left');
    } finally {
        server.request = request;
        history.replaceState(null, '', '/');
    }
};

test('ext.preview is closed by the back button', () => inFolder('/below/', async () => {
    let changes = 0;
    event.sub('location.changed', () => {
        changes += 1;
    });
    previewHistory.enter(close);
    assert.ok(isPreview());
    assert.equal(win.location.pathname, '/below/', 'the address stays');
    await back();
    assert.equal(closed, 1);
    assert.ok(!isPreview());
    assert.equal(changes, 0, 'the folder is not shown again');
}));

test('ext.preview leaves the history when it is closed', () => inFolder('/closed/', async () => {
    previewHistory.enter(close);
    close();
    await wait();
    assert.equal(closed, 1, 'not twice');
    assert.ok(!isPreview());

    // the next one is opened before the browser is back
    previewHistory.enter(close);
    close();
    previewHistory.enter(close);
    await wait();
    assert.equal(closed, 2, 'it stays open');
    assert.ok(isPreview());
    await back();
    assert.equal(closed, 3);
}));

test('ext.preview stays open when the page was busy', () => inFolder('/busy/', async () => {
    previewHistory.enter(close);
    close();
    previewHistory.enter(close);
    const start = Date.now();
    while (Date.now() - start < 1200) {
        // a large preview is made
    }
    await wait();
    assert.equal(closed, 1, 'the late event belongs to the first one');
    assert.ok(isPreview());
    await back();
    assert.equal(closed, 2);
}));
