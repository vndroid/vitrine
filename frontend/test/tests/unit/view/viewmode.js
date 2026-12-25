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
        assert.equal(view.getSize(), view.getSizes()[idx + 1]);
        assert.equal(isOpen(), true, type);
    });
    assert.equal(store.get('sidebarIsVisible'), true);
});

test('view.sidebar toggles what is on screen', () => {
    start();
    click('sidebar-toggle');
    // closed in another tab of the browser
    store.put('sidebarIsVisible', false);
    click('sidebar-toggle');
    assert.equal(isOpen(), false);
});
