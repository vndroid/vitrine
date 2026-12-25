import scar from 'scar';
import config from '../../../../src/js/lib/config.js';
import store from '../../../../src/js/lib/core/store.js';

const {test, assert} = scar;
const doc = global.window.document;
const html = doc.documentElement;

// the modules read the configuration when they are loaded
Object.assign(config, {
    setup: {PUBLIC_HREF: '/_vitrine/public/', ASSET_VERSION: 'test', IMAGES_VERSION: 'images', ROOT_HREF: '/'},
    options: {...config.options}
});
const {default: settings} = await import('../../../../src/js/lib/core/settings.js');
const {default: sidebar} = await import('../../../../src/js/lib/view/sidebar.js');

// loads the module like on a page with these options and this attribute
let count = 0;
const load = async (options, scheme) => {
    settings.view = {...settings.view, colorSchemes: ['auto', 'light', 'dark'], ...options};
    html.setAttribute('data-color-scheme', scheme);
    sidebar.$el.find('#colorscheme-settings').rm();
    doc.body.replaceChildren(sidebar.$el[0]);
    const {default: colorscheme} = await import(`../../../../src/js/lib/view/colorscheme.js?${count += 1}`);
    return colorscheme;
};
const buttons = () => [...doc.querySelectorAll('#colorscheme-settings .button')];
const names = els => els.map(el => el.id.replace('colorscheme-', '')).join(' ');
const active = () => names(buttons().filter(el => el.classList.contains('active')));

test('view.colorscheme offers the allowed schemes, the default first', async () => {
    await load({}, 'auto');
    assert.equal(names(buttons()), 'auto light dark');
    assert.equal(active(), 'auto');
    await load({colorSchemes: ['dark', 'blue', 'light']}, 'light');
    assert.equal(names(buttons()), 'dark light');
    assert.equal(active(), 'light', 'the stored one, set by pre.js');
});

test('view.colorscheme switches the page and stores the choice', async () => {
    const colorscheme = await load({}, 'auto');
    ['dark', 'light', 'auto', 'dark'].forEach(scheme => {
        doc.getElementById('colorscheme-' + scheme).click();
        assert.equal(html.getAttribute('data-color-scheme'), scheme);
        assert.equal(store.get('colorScheme'), scheme);
        assert.equal(active(), scheme);
        assert.equal(colorscheme.get(), scheme);
    });
});

test('view.colorscheme shows no buttons for a single scheme', async () => {
    for (const colorSchemes of [['light'], [], ['blue']]) {
        const colorscheme = await load({colorSchemes}, 'light');
        assert.equal(buttons().length, 0);
        assert.equal(doc.querySelector('.l10n-appearance'), null);
        assert.equal(colorscheme.get(), 'light');
    }
});
