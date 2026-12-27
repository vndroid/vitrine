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
        details: [20, 30, 40, 60, 80],
        grid: [40, 60, 80, 110, 140],
        icons: [80, 110, 140, 180, 240]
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

test('view.viewmode keeps the place of the slider when the view changes', () => {
    start();
    const slider = doc.getElementById('viewmode-size');
    const state = mode => {
        click('viewmode-' + mode);
        return [view.getSize(), Number(slider.value), slider.getAttribute('aria-valuetext')];
    };
    const modes = ['details', 'grid', 'icons'];
    const pairs = modes.flatMap(from => modes.map(to => [from, to]));
    pairs.forEach(([from, to]) => view.getSizes(from).forEach((before, step) => {
        click('viewmode-' + from);
        view.setSize(before);
        const size = view.getSizes(to)[step];
        assert.deepEqual(state(to), [size, step, size + ' px'], `${from} to ${to}`);
    }));
    store.put('view', undefined);
    assert.deepEqual([view.getMode(), view.getSize()], ['icons', 240], 'what is on the screen');
    assert.deepEqual(state('icons'), [80, 0, '80 px'], 'the visitor has deleted the data of the page');
});

test('view.view keeps the proportion if the views have different numbers of steps', async () => {
    const {view: options} = settings;
    const stored = store.get('view');
    // the default of older versions: 4, 5 and 7 steps
    settings.view = {...options, sizes: [20, 40, 60, 80, 100, 140, 180, 220, 260, 300]};
    try {
        const {default: other} = await import('../../../../src/js/lib/view/view.js?proportion');
        other.$el.rm();
        const change = (from, size, to) => {
            other.setMode(from);
            other.setSize(size);
            other.setMode(to);
            return other.getSize();
        };
        const ends = {details: [20, 80], grid: [40, 140], icons: [80, 300]};
        const pairs = Object.keys(ends).flatMap(from => Object.keys(ends).map(to => [from, to]));
        pairs.forEach(([from, to]) => {
            assert.equal(change(from, ends[from][0], to), ends[to][0], `${from} to ${to}`);
            assert.equal(change(from, ends[from][1], to), ends[to][1], `${from} to ${to}`);
        });
        assert.equal(change('details', 40, 'icons'), 140, 'the second of 4 and the third of 7');
        assert.equal(change('icons', 140, 'details'), 40, 'and back');
    } finally {
        settings.view = options;
        store.put('view', stored);
    }
});

test('view.view takes the nearest size for one that it does not have', async () => {
    const {view: options} = settings;
    const stored = store.get('view');
    settings.view = {...options, sizes: [20, 40, 80, 120, 240]};
    const start2 = async (mode, size) => {
        store.put('view', {mode, size});
        const {default: other} = await import(`../../../../src/js/lib/view/view.js?${mode}${size}`);
        other.$el.rm();
        return [other.getMode(), other.getSize()];
    };
    try {
        assert.deepEqual(await start2('icons', 300), ['icons', 240]);
        assert.deepEqual(await start2('icons', 100), ['icons', 80]);
        assert.deepEqual(await start2('icons', 20), ['icons', 80], 'smaller than the view shows');
        assert.deepEqual(await start2('grid', 130), ['grid', 120]);
        assert.deepEqual(await start2('details', 300), ['details', 80], 'larger than the view shows');
        assert.deepEqual(await start2('details', 'x'), ['details', 20], 'the default');
    } finally {
        settings.view = options;
        store.put('view', stored);
    }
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
        other.setSize(40);
        assert.equal(other.getSize(), 40, 'the choice of the visitor');
    } finally {
        settings.view = options;
        store.put('view', stored);
        if (other) {
            other.$el.rm();
        }
    }
});

test('view.view makes icons without a thumbnail grow with the view', async () => {
    const {view: options} = settings;
    // the limits of the icons in the styles of the view that was loaded last
    const icons = mode => {
        const text = [...doc.head.querySelectorAll('style')].pop().textContent;
        const re = new RegExp(`view-${mode}\\.view-size-(\\d+) \\.\\w+ img:not\\(\\.thumb\\) {max-width: (\\d+)px; max-height: \\2px}`, 'g');
        return [...text.matchAll(re)].map(match => match.slice(1).map(Number));
    };
    const load = async (maxIconSize, name) => {
        settings.view = {...options, sizes: [20, 40, 60, 80, 160, 300], maxIconSize};
        const {default: other} = await import('../../../../src/js/lib/view/view.js?' + name);
        other.$el.rm();
        return ['details', 'grid', 'icons'].map(mode => icons(mode).map(([, px]) => px));
    };
    const stored = store.get('view');
    try {
        assert.deepEqual(await load(null, 'grow'), [
            [20, 40, 50, 60, 60, 60],
            [40, 40, 50, 60, 90, 90],
            [40, 40, 40, 40, 80, 150]
        ]);
        assert.deepEqual(await load(40, 'limit'), [
            [20, 40, 40, 40, 40, 40],
            [40, 40, 40, 40, 40, 40],
            [40, 40, 40, 40, 40, 40]
        ], 'a configuration with the old default looks as before');
        assert.deepEqual((await load(1000, 'full'))[2], [80, 80, 80, 80, 160, 300], 'like thumbnails');
    } finally {
        settings.view = options;
        store.put('view', stored);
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

test('view.view shows a note for as long as the items it belongs to', () => {
    start();
    const note = doc.getElementById('view-note');
    const isShown = () => note.style.display !== 'none' && !note.classList.contains('hidden');
    assert.ok(!isShown(), 'not at the start');
    view.setItems([], 'searchPart');
    assert.ok(isShown());
    assert.ok(note.classList.contains('l10n-searchPart'));
    view.setItems([]);
    assert.ok(!isShown(), 'gone with the next items');
    view.setItems([], 'searchPart');
    view.setLocation({content: {}, label: 'folder'});
    assert.ok(!isShown(), 'gone with the folder');
});
