import util from '../util/index.js';
import resource from '../core/resource.js';
import allsettings from '../core/settings.js';
import store from '../core/store.js';
import sidebar from './sidebar.js';
const {each, intersection, dom, asButton} = util;


const schemes = ['auto', 'light', 'dark'];
const settings = Object.assign({
    colorSchemes: schemes
}, allsettings.view);
const checkedSchemes = intersection(settings.colorSchemes, schemes);
// the styles depend on this attribute of the page; the server sends it with
// the default scheme and pre.js replaces that with the stored one
const attr = 'data-color-scheme';
const storekey = 'colorScheme';
const settingsTpl =
        '<div id="colorscheme-settings" class="block l10n_al-appearance" role="group"><h1 class="l10n-appearance">Appearance</h1></div>';
const schemeTpl =
        `<div id="colorscheme-[SCHEME]" class="button scheme">
            <img src="${resource.image('scheme-[SCHEME]')}" alt=""/>
        </div>`;
const names = {auto: 'schemeAuto', light: 'schemeLight', dark: 'schemeDark'};
const $html = dom(global.window.document.documentElement);


const get = () => $html.attr(attr);

const update = () => {
    dom('#colorscheme-settings .scheme').rmCls('active').attr('aria-pressed', false);
    dom('#colorscheme-' + get()).addCls('active').attr('aria-pressed', true);
};

const set = scheme => {
    store.put(storekey, scheme);
    $html.attr(attr, scheme);
    update();
};

const init = () => {
    if (checkedSchemes.length < 2) {
        return;
    }

    const $block = dom(settingsTpl);
    each(checkedSchemes, scheme => {
        asButton(dom(schemeTpl.replace(/\[SCHEME\]/g, scheme)), names[scheme])
            .on('click', () => set(scheme))
            .appTo($block);
    });
    $block.appTo(sidebar.$el);
    update();
};


init();

export default {
    get
};
