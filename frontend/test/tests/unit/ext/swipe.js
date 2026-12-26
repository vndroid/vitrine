import scar from 'scar';
import util from '../../../../src/js/lib/util/index.js';
import swipe from '../../../../src/js/lib/ext/preview/swipe.js';

const {test, assert} = scar;
const {dom} = util;
const win = global.window;
const doc = win.document;
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));

// Returns touch(type, x, y), which sends an event to the picture or another
// element, and the calls of move. The window is 1000px wide.
const setup = ({count = 3, content = '<img id="picture"/>'} = {}) => {
    doc.body.innerHTML = `<div id="overlay"><div id="container">${content}</div><div id="pv-bottombar"><i></i></div></div>`;
    const overlay = dom('#overlay')[0];
    const container = dom('#container')[0];
    Reflect.defineProperty(overlay, 'clientWidth', {value: 1000, configurable: true});
    Reflect.defineProperty(doc.documentElement, 'clientWidth', {value: 1000, configurable: true});
    const moves = [];
    swipe.watch(overlay, container, {canMove: () => count > 1, move: delta => moves.push(delta)});
    const touch = (type, points, el = container.firstElementChild) => {
        const ev = new win.Event('touch' + type, {bubbles: true, cancelable: true});
        ev.touches = points.map(([clientX, clientY]) => ({clientX, clientY}));
        el.dispatchEvent(ev);
        return ev.defaultPrevented;
    };
    const drag = (from, to, el) => {
        touch('start', [from], el);
        touch('move', [to], el);
        touch('end', [], el);
    };
    return {moves, touch, drag, shift: () => container.style.transform};
};

test('ext.preview.swipe follows the finger and moves on', async () => {
    const {moves, touch, shift} = setup();
    touch('start', [[500, 300]]);
    assert.equal(touch('move', [[497, 300]]), false, 'no direction yet');
    assert.equal(shift(), '');
    assert.equal(touch('move', [[400, 310]]), true, 'the browser must not pan');
    assert.equal(shift(), 'translateX(-100px)');
    touch('end', []);
    assert.equal(shift(), 'translateX(-1000px)', 'leaves');
    assert.deepEqual(moves, []);
    await wait(200);
    assert.deepEqual(moves, [1]);
    assert.equal(shift(), '', 'back in its place for the next file');

    touch('start', [[500, 300]]);
    touch('move', [[600, 300]]);
    touch('end', []);
    touch('start', [[500, 300]]);
    assert.deepEqual(moves, [1, -1], 'the next touch does not wait');
    touch('end', []);
    await wait(200);
    assert.deepEqual(moves, [1, -1], 'only once');
});

test('ext.preview.swipe springs back', async () => {
    const {moves, touch, drag, shift} = setup();
    drag([500, 300], [441, 300]);
    assert.equal(shift(), '', 'too short');

    touch('start', [[500, 300]]);
    touch('move', [[300, 300]]);
    touch('start', [[300, 300], [600, 300]]);
    assert.equal(shift(), '', 'a second finger');
    touch('move', [[200, 300], [700, 300]]);
    assert.equal(shift(), '');
    touch('end', []);

    touch('start', [[500, 300]]);
    touch('move', [[300, 300]]);
    touch('cancel', []);
    assert.equal(shift(), '', 'cancelled by the system');

    await wait(200);
    assert.deepEqual(moves, []);
});

test('ext.preview.swipe leaves other gestures alone', async () => {
    const {moves, touch, drag} = setup();
    drag([500, 300], [500, 100]);
    drag([500, 300], [400, 200]);
    touch('start', [[500, 300]]);
    touch('move', [[500, 280]]);
    assert.equal(touch('move', [[300, 280]]), false, 'still scrolls');
    touch('end', []);
    drag([10, 300], [400, 300]);
    drag([990, 300], [600, 300]);
    drag([500, 300], [300, 300], dom('#pv-bottombar i')[0]);
    await wait(200);
    assert.deepEqual(moves, []);

    win.visualViewport = {scale: 2};
    drag([500, 300], [300, 300]);
    Reflect.deleteProperty(win, 'visualViewport');
    await wait(200);
    assert.deepEqual(moves, [], 'moves a zoomed picture');

    const single = setup({count: 1});
    single.drag([500, 300], [300, 300]);
    const video = setup({content: '<video></video>'});
    video.drag([500, 300], [300, 300]);
    await wait(200);
    assert.deepEqual([...single.moves, ...video.moves], []);
});

test('ext.preview.swipe does not disturb wide code and a selection', async () => {
    const {moves, drag} = setup({content: '<div id="text"><pre style="overflow-x: auto">code</pre><p>text</p></div>'});
    const pre = dom('#text pre')[0];
    const text = dom('#text p')[0];
    drag([500, 300], [300, 300], pre);
    await wait(200);
    assert.deepEqual(moves, [1], 'nothing to scroll');

    Reflect.defineProperty(pre, 'scrollWidth', {value: 900});
    drag([500, 300], [300, 300], pre);
    await wait(200);
    assert.deepEqual(moves, [1], 'scrolls');

    win.getSelection().selectAllChildren(text);
    drag([500, 300], [300, 300], text);
    await wait(200);
    assert.deepEqual(moves, [1], 'changes the selection');
    win.getSelection().removeAllRanges();
    drag([500, 300], [300, 300], text);
    await wait(200);
    assert.deepEqual(moves, [1, 1]);
});
