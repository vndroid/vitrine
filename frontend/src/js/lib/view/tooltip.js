import util from '../util/index.js';
import allsettings from '../core/settings.js';
import base from './base.js';
const {dom} = util;


const win = global.window;
const doc = win.document;
const settings = Object.assign({
    tooltips: true
}, allsettings.view);
// The buttons that only have an icon, and the slider for the size; their names
// are there for screen readers. In the menu only the buttons in groups: a single
// one has its name as the heading.
const buttons = [
    '#topbar [role="button"][aria-label]',
    '#sidebar [role="group"] [role="button"][aria-label]',
    '#viewmode-size[aria-label]'
].join();
const gap = 4;
const $tip = dom('<div id="tooltip" class="hidden" aria-hidden="true"></div>');
let hovered = null;


const hide = () => $tip.hide();

// Below the button, or above it at the end of the window, and never beyond the
// edges. It belongs to the page: the menu and the top bar would cut it off.
const show = button => {
    const {left, width, top, bottom} = button.getBoundingClientRect();
    const {clientWidth, clientHeight} = doc.documentElement;
    const tip = $tip.text(button.getAttribute('aria-label')).show()[0];
    const x = Math.min(left + width / 2 - tip.offsetWidth / 2, clientWidth - tip.offsetWidth - gap);
    const isAbove = bottom + gap + tip.offsetHeight > clientHeight;
    tip.style.left = Math.max(x, gap) + 'px';
    tip.style.top = (isAbove ? top - gap - tip.offsetHeight : bottom + gap) + 'px';
};

const onPointerOver = ev => {
    // a finger does not rest on a button, the name would stay after a tap
    const button = ev.pointerType === 'touch' ? null : ev.target.closest(buttons);
    if (button === hovered) {
        return;
    }
    hovered = button;
    if (button) {
        show(button);
    } else {
        hide();
    }
};

const onLeave = () => {
    hovered = null;
    hide();
};

const onFocus = ev => {
    if (ev.target.matches(buttons) && ev.target.matches(':focus-visible')) {
        show(ev.target);
    }
};

const init = () => {
    if (!settings.tooltips) {
        return;
    }

    $tip.appTo(base.$root);
    doc.addEventListener('pointerover', onPointerOver);
    doc.documentElement.addEventListener('pointerleave', onLeave);
    doc.addEventListener('focusin', onFocus);
    doc.addEventListener('focusout', hide);
    // It is in the way of what a click opens. First here, because the click can
    // move the focus of the keyboard to another button.
    doc.addEventListener('click', hide, true);
    doc.addEventListener('keydown', ev => ev.key === 'Escape' && hide(), true);
    doc.addEventListener('scroll', hide, true);
    win.addEventListener('resize', hide);
};


init();
