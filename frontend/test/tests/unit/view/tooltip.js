import scar from 'scar';
import util from '../../../../src/js/lib/util/index.js';
import settings from '../../../../src/js/lib/core/settings.js';

const {test, assert} = scar;
const {dom, asButton} = util;
const win = global.window;
const doc = win.document;
const {default: base} = await import('../../../../src/js/lib/view/base.js');
const {default: sidebar} = await import('../../../../src/js/lib/view/sidebar.js');
await import('../../../../src/js/lib/view/tooltip.js');

const tip = doc.getElementById('tooltip');
const isShown = () => !tip.classList.contains('hidden');
const fire = (el, type, init) => el.dispatchEvent(Object.assign(new win.Event(type, {bubbles: true, cancelable: true}), init));
const over = (el, pointerType = 'mouse') => fire(el, 'pointerover', {pointerType});

// a page with the menu, named like by the translation
const start = () => {
    doc.body.replaceChildren(base.$topbar[0], sidebar.$el[0], base.$mainrow[0], tip);
    const menu = doc.getElementById('sidebar-toggle');
    const grid = doc.getElementById('viewmode-grid');
    menu.setAttribute('aria-label', 'menu');
    grid.setAttribute('aria-label', 'grid');
    over(doc.body);
    return {menu, grid};
};

test('view.tooltip shows the name of a button', () => {
    const {menu, grid} = start();
    assert.equal(isShown(), false);
    over(menu.querySelector('img'));
    assert.ok(isShown());
    assert.equal(tip.textContent, 'menu');
    assert.equal(tip.getAttribute('aria-hidden'), 'true', 'screen readers know the name already');
    over(grid);
    assert.equal(tip.textContent, 'grid');
    const slider = doc.getElementById('viewmode-size');
    slider.setAttribute('aria-label', 'Size');
    over(slider);
    assert.equal(tip.textContent, 'Size');
    menu.setAttribute('aria-label', 'Menü');
    over(menu);
    assert.equal(tip.textContent, 'Menü', 'in the language of the page');
    over(base.$content[0]);
    assert.equal(isShown(), false);
    over(menu);
    fire(doc.documentElement, 'pointerleave');
    assert.equal(isShown(), false, 'the mouse left the window');
});

test('view.tooltip is not in the way', () => {
    const {menu, grid} = start();
    over(menu, 'touch');
    assert.equal(isShown(), false, 'not after a tap');
    over(menu);
    menu.click();
    assert.equal(isShown(), false, 'a click hides it');
    over(menu.querySelector('img'));
    assert.equal(isShown(), false, 'until the mouse comes back');
    over(doc.body);
    over(menu);
    assert.ok(isShown());
    fire(menu, 'keydown', {key: 'Escape'});
    assert.equal(isShown(), false);
    over(grid);
    fire(sidebar.$el[0], 'scroll');
    assert.equal(isShown(), false);
    over(doc.body);
    over(base.$topbar[0]);
    assert.equal(isShown(), false, 'only buttons');
    const single = asButton(dom('<div class="block"><h1>Tree</h1><div class="button"></div></div>').appTo(sidebar.$el).find('.button'), 'tree');
    single.attr('aria-label', 'Tree');
    over(single[0]);
    assert.equal(isShown(), false, 'the heading of a single button has its name');
    single.parent().rm();
});

test('view.tooltip stays in the window', () => {
    const {menu} = start();
    // jsdom has no layout
    const sizes = [[doc.documentElement, {clientWidth: 320, clientHeight: 400}], [tip, {offsetWidth: 100, offsetHeight: 30}]];
    const eachSize = fn => sizes.forEach(([el, props]) => Object.entries(props).forEach(([key, value]) => fn(el, key, value)));
    eachSize((el, key, value) => Reflect.defineProperty(el, key, {value, configurable: true}));
    const at = (left, top) => {
        menu.getBoundingClientRect = () => ({left, top, width: 48, height: 48, right: left + 48, bottom: top + 48});
        over(doc.body);
        over(menu);
        return [tip.style.left, tip.style.top];
    };
    try {
        assert.deepEqual(at(100, 0), ['74px', '52px'], 'centered below');
        assert.deepEqual(at(0, 0), ['4px', '52px'], 'left edge');
        assert.deepEqual(at(272, 0), ['216px', '52px'], 'right edge');
        assert.deepEqual(at(100, 340), ['74px', '306px'], 'above at the end of the window');
    } finally {
        Reflect.deleteProperty(menu, 'getBoundingClientRect');
        eachSize((el, key) => Reflect.deleteProperty(el, key));
    }
});

test('view.tooltip can be switched off', async () => {
    const {view} = settings;
    settings.view = {...view, tooltips: false};
    try {
        doc.body.replaceChildren();
        await import('../../../../src/js/lib/view/tooltip.js?off');
        assert.equal(doc.getElementById('tooltip'), null);
    } finally {
        settings.view = view;
    }
});
