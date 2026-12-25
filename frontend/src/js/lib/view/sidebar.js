import util from '../util/index.js';
import resource from '../core/resource.js';
import allsettings from '../core/settings.js';
import store from '../core/store.js';
import base from './base.js';
const {dom, stopEvent, asButton, hasFocus, focus} = util;



const doc = global.window.document;
const settings = Object.assign({
    disableSidebar: false
}, allsettings.view);
const storekey = 'sidebarIsVisible';
const sidebarTpl = '<div id="sidebar" class="l10n_al-menu" role="region"></div>';
const toggleTpl =
        `<div id="sidebar-toggle" class="tool">
            <img alt=""/>
        </div>`;


const init = () => {
    const $sidebar = dom(sidebarTpl).hide();
    const $toggle = asButton(dom(toggleTpl), 'menu').attr('aria-controls', 'sidebar');
    const $img = $toggle.find('img');

    const update = isVisible => {
        $toggle.attr('aria-expanded', !!isVisible);
        if (isVisible) {
            $toggle.addCls('active');
            $img.attr('src', resource.image('back'));
            $sidebar.show();
        } else {
            $toggle.rmCls('active');
            $img.attr('src', resource.image('sidebar'));
            $sidebar.hide();
        }
    };

    const setVisible = isVisible => {
        const hadFocus = hasFocus($sidebar[0]);
        store.put(storekey, isVisible);
        update(isVisible);
        if (hadFocus && !isVisible) {
            focus($toggle[0]);
        }
    };

    // after a choice in the sidebar; the second click of a double click would
    // otherwise open the folder that is now below the pointer
    const close = () => {
        setVisible(false);
        doc.addEventListener('click', ev => ev.detail > 1 && stopEvent(ev), {capture: true, once: true});
    };

    if (!settings.disableSidebar) {
        // in front of the list, for the tab key; the styles place it
        $sidebar.preTo(base.$mainrow).on('keydown', ev => {
            if (ev.key === 'Escape' && ev.target.tagName !== 'SELECT') {
                setVisible(false);
            }
        });
        // what is on screen counts, another tab can have changed the store
        $toggle.appTo(base.$toolbar).on('click', () => setVisible($sidebar.isHidden()));
        update(store.get(storekey));
    }

    return {
        $el: $sidebar,
        close
    };
};

export default init();
