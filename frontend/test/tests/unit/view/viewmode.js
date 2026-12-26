import scar from 'scar';
import config from '../../../../src/js/lib/config.js';
import store from '../../../../src/js/lib/core/store.js';

const {test, assert} = scar;
const win = global.window;
const doc = win.document;

// the modules read the configuration when they are loaded
Object.assign(config, {
    setup: {PUBLIC_HREF: '/_vitrine/public/', ASSET_VERSION: 'test', IMAGES_VERSION: 'images', ROOT_HREF: '/'},
    options: {...config.options}
});
const {default: base} = await import('../../../../src/js/lib/view/base.js');
const {default: sidebar} = await import('../../../../src/js/lib/view/sidebar.js');
const {default: view} = await import('../../../../src/js/lib/view/view.js');
await import('../../../../src/js/lib/view/viewmode.js');

const {default: settings} = await import('../../../../src/js/lib/core/settings.js');

const click = id => doc.getElementById(id).click();
const isOpen = () => {
    const open = !sidebar.$el.isHidden();
    assert.equal(doc.getElementById('sidebar-toggle').classList.contains('active'), open, 'the button shows the state');
    return open;
};

// a page with a closed sidebar and the details view
const start = () => {
    doc.body.replaceChildren(base.$topbar[0], base.$mainrow[0]);
    sidebar.close();
    view.setMode('details');
    view.setSize(20);
};

test('view.viewmode closes the sidebar after a click on a mode', () => {
    start();
    ['grid', 'icons', 'details', 'details'].forEach(mode => {
        click('sidebar-toggle');
        assert.equal(isOpen(), true);
        click('viewmode-' + mode);
        assert.equal(view.getMode(), mode);
        assert.equal(isOpen(), false, mode);
        assert.equal(store.get('sidebarIsVisible'), false, 'the next page starts without it');
    });
});

test('view.viewmode ignores the second click of a double click', () => {
    start();
    const link = doc.createElement('a');
    base.$content[0].append(link);
    const press = detail => {
        const ev = new win.MouseEvent('click', {bubbles: true, cancelable: true, detail});
        link.dispatchEvent(ev);
        return ev.defaultPrevented;
    };
    click('sidebar-toggle');
    click('viewmode-grid');
    assert.equal(press(2), true, 'the link was below the sidebar');
    assert.equal(press(2), false, 'only the next click');
    click('sidebar-toggle');
    click('viewmode-grid');
    assert.equal(press(1), false, 'a click of its own');
    link.remove();
});

test('view.viewmode keeps the sidebar while the size changes', () => {
    start();
    click('sidebar-toggle');
    const slider = doc.getElementById('viewmode-size');
    ['input', 'change'].forEach((type, idx) => {
        slider.value = idx + 1;
        slider.dispatchEvent(new win.Event(type, {bubbles: true}));
        assert.equal(view.getSize(), view.getSizes('details')[idx + 1]);
        assert.equal(isOpen(), true, type);
    });
    assert.equal(store.get('sidebarIsVisible'), true);
});

test('view.viewmode has a slider with the sizes that differ in the view', () => {
    start();
    const slider = doc.getElementById('viewmode-size');
    const steps = {
        details: [20, 40, 60, 80],
        grid: [40, 60, 80, 100, 150, 200],
        icons: [80, 100, 150, 200, 250, 300, 350, 400]
    };
    Object.entries(steps).forEach(([mode, sizes]) => {
        assert.deepEqual(view.getSizes(mode), sizes, mode);
        click('viewmode-' + mode);
        assert.equal(slider.max, String(sizes.length - 1), mode);
        const shown = sizes.map((size, idx) => {
            slider.value = idx;
            slider.dispatchEvent(new win.Event('input', {bubbles: true}));
            assert.deepEqual([view.getSize(), slider.value], [size, String(idx)], mode);
            return slider.getAttribute('aria-valuetext');
        });
        assert.equal(new Set(shown).size, sizes.length, 'every step changes something');
        assert.ok(!slider.classList.contains('invisible'));
    });
});

test('view.viewmode keeps the size when the view changes', () => {
    start();
    const slider = doc.getElementById('viewmode-size');
    const state = mode => {
        click('viewmode-' + mode);
        return [view.getSize(), slider.value, slider.getAttribute('aria-valuetext')];
    };
    assert.deepEqual(state('icons'), [20, '0', '80 px']);
    assert.deepEqual(state('details'), [20, '0', '20 px']);
    view.setSize(300);
    assert.deepEqual(state('details'), [300, '3', '80 px'], 'the last step');
    assert.deepEqual(state('grid'), [300, '5', '160 px']);
    assert.deepEqual(state('icons'), [300, '5', '300 px']);
});

test('view.view starts with the first size of the configuration', async () => {
    const {view: options} = settings;
    const stored = store.get('view');
    settings.view = {...options, sizes: [60, 20, 40, 100, 80]};
    store.put('view', undefined);
    let other;
    try {
        ({default: other} = await import('../../../../src/js/lib/view/view.js?sizes'));
        assert.equal(other.getSize(), 60);
        assert.deepEqual(other.getSizes('grid'), [40, 60, 80, 100], 'the slider goes from small to large');
        other.setSize(100);
        other.setMode('grid');
        assert.equal(other.getSize(), 100, 'the choice of the visitor');
    } finally {
        settings.view = options;
        store.put('view', stored);
        if (other) {
            other.$el.rm();
        }
    }
});

test('view.sidebar toggles what is on screen', () => {
    start();
    click('sidebar-toggle');
    // closed in another tab of the browser
    store.put('sidebarIsVisible', false);
    click('sidebar-toggle');
    assert.equal(isOpen(), false);
});
