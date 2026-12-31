import util from '../../util/index.js';
import event from '../../core/event.js';
import resource from '../../core/resource.js';
import allsettings from '../../core/settings.js';
import store from '../../core/store.js';
import checksum from '../checksum.js';
import history from './history.js';
import photo from './photo.js';
import swipe from './swipe.js';
const unsupportedTpl =
        `<div id="pv-content-unsupported" role="alert">
            <p></p>
            <a class="l10n-download"></a>
        </div>`;
const {each, isFn, dom, includes, compact, stopEvent, asButton, hasFocus, focus} = util;


const win = global.window;
const settings = Object.assign({
    enabled: true
}, allsettings.preview);
const overlayTpl =
        `<div id="pv-overlay" role="dialog" aria-modal="true" tabindex="-1">
            <div id="pv-status" class="sr-only" role="status"></div>
            <div id="pv-container"></div>
            <div id="pv-spinner"><img alt="" class="back"/><img alt="" class="spinner" src="${resource.image('spinner')}"/></div>
            <div id="pv-prev-area" class="hof" aria-hidden="true"><img alt="" src="${resource.image('preview-prev')}"/></div>
            <div id="pv-next-area" class="hof" aria-hidden="true"><img alt="" src="${resource.image('preview-next')}"/></div>
            <div id="pv-bottombar" class="clearfix hof">
                <ul id="pv-buttons" role="group">
                    <li id="pv-bar-close" class="bar-right bar-button"><img alt="" src="${resource.image('preview-close')}"/><span class="bar-tip l10n-close"></span></li>
                    <li id="pv-bar-raw" class="bar-right" role="none"><a class="bar-button" target="_blank"><img alt="" src="${resource.image('preview-raw')}"/></a><span class="bar-tip"></span></li>
                    <li id="pv-bar-checksum" class="bar-right bar-button"><img alt="" src="${resource.image('preview-checksum')}"/><span class="bar-tip l10n-sumStart"></span></li>
                    <li id="pv-bar-photo" class="bar-right bar-button"><img alt="" src="${resource.image('preview-photo')}"/><span class="bar-tip l10n-photoInfo"></span></li>
                    <li id="pv-bar-fullscreen" class="bar-right bar-button"><img alt="" src="${resource.image('preview-fullscreen')}"/><span class="bar-tip l10n-fullscreen"></span></li>
                    <li id="pv-bar-next" class="bar-right bar-button"><img alt="" src="${resource.image('preview-next')}"/><span class="bar-tip l10n-next"></span></li>
                    <li id="pv-bar-idx" class="bar-right bar-label" role="none"></li>
                    <li id="pv-bar-prev" class="bar-right bar-button"><img alt="" src="${resource.image('preview-prev')}"/><span class="bar-tip l10n-previous"></span></li>
                </ul>
            </div>
        </div>`;
const storekey = 'ext/preview';
// previews with text to select, copy and scroll
const textPreviews = '#pv-content-txt, #pv-content-pkg';
const selectable = textPreviews + ', .pv-popup';
// previews that keep the bar in the fullscreen mode: the pointer events in the
// iframe of a PDF or a web page can't show it again, and a package is downloaded with it
const barPreviews = '#pv-content-pdf, #pv-content-html, #pv-content-pkg';

let isFullscreen = store.get(storekey) || false;
let userAliveTimeoutId = null;
let spinnerIsVisible = false;
let spinnerTimeoutId = null;
let session = null;
let opener = null; // had the focus before
let scrolled = null; // its scroll bar is shown
let scrolledTimeoutId = null;
let popup = null; // the open panel above the bar, see popups
let photoInfo = null; // what the camera wrote about the current item
let isPhotoWanted = false; // its panel stays open for the next photos
let leaveFns = []; // stop what a viewer does for the current item

const viewers = [];
let check = null; // see registerCheck
let pending = null; // the clicked item that is being checked
const checked = new WeakSet();

// The scroll bars of a preview are shown while it scrolls and while the mouse is
// on them.
const showScrollbar = el => {
    if (scrolled && scrolled !== el) {
        scrolled.classList.remove('scrolling');
    }
    scrolled = el;
    el.classList.add('scrolling');
    win.clearTimeout(scrolledTimeoutId);
    scrolledTimeoutId = win.setTimeout(() => el.classList.remove('scrolling'), 1000);
};

const isOnScrollbar = ({target, clientX, clientY}) => {
    const rect = target.getBoundingClientRect();
    return target.scrollHeight > target.clientHeight && clientX >= rect.left + target.clientLeft + target.clientWidth ||
        target.scrollWidth > target.clientWidth && clientY >= rect.top + target.clientTop + target.clientHeight;
};

const watchScrollbars = overlay => {
    overlay.addEventListener('scroll', ev => showScrollbar(ev.target), true);
    overlay.addEventListener('mousemove', ev => {
        if (isOnScrollbar(ev)) {
            showScrollbar(ev.target);
        }
    }, true);
};

const centerContent = () => {
    const $container = dom('#pv-container');

    const container = $container[0];
    const content = $container.children()[0];
    if (!container || !content) {
        return;
    }

    // centered with all the height it can have, see preview-pkg.js
    content.style.maxHeight = '';
    const containerW = container.offsetWidth;
    const containerH = container.offsetHeight;
    const contentW = content.offsetWidth;
    const contentH = content.offsetHeight;

    dom(content).css({
        left: (containerW - contentW) * 0.5 + 'px',
        top: (containerH - contentH) * 0.5 + 'px'
    });
};

const updateGui = () => {
    const docEl = win.document.documentElement;
    const winWidth = docEl.clientWidth;
    const winHeight = docEl.clientHeight;
    const margin = isFullscreen ? 0 : 20;
    // the bar must not cover what is at the bottom of these
    const barHeight = isFullscreen && !dom(barPreviews)[0] ? 0 : 48;

    dom('#pv-container').css({
        width: winWidth - 2 * margin + 'px',
        height: winHeight - 2 * margin - barHeight + 'px',
        left: margin + 'px',
        top: margin + 'px'
    });

    dom('#pv-spinner').css({
        left: winWidth * 0.5 + 'px',
        top: winHeight * 0.5 + 'px'
    });

    if (isFullscreen) {
        dom('#pv-overlay').addCls('fullscreen');
        dom('#pv-bar-fullscreen').find('img').attr('src', resource.image('preview-no-fullscreen'));
    } else {
        dom('#pv-overlay').rmCls('fullscreen');
        dom('#pv-bar-fullscreen').find('img').attr('src', resource.image('preview-fullscreen'));
    }

    dom('#pv-bar-fullscreen').attr('aria-pressed', isFullscreen);

    centerContent();

    if (isFn(session && session.adjust)) {
        session.adjust();
    }
};

const setIndex = (idx, total) => {
    dom('#pv-bar-idx').text(`${idx}/${total}`).show();
};

// The browser shows the file in a new tab. It can't show some files at all,
// these are downloads.
const setRawLink = (item, isDownload) => {
    const $raw = dom('#pv-bar-raw').show();
    const $link = $raw.find('a').attr('href', item.absHref);
    if (isDownload) {
        $link.rmAttr('target').attr('download', item.label);
    } else {
        $link.rmAttr('download').attr('target', '_blank');
    }
    const name = isDownload ? 'download' : 'openInTab';
    $raw.find('.bar-tip').attr('class', 'bar-tip l10n-' + name);
    $link.attr('class', 'bar-button l10n_al-' + name);
    event.pub('l10n.refresh', $raw);
};

const setLabels = labels => {
    dom('#pv-buttons .bar-left').rm();
    each(labels, label => {
        dom('<li role="none"></li>')
            .addCls('bar-left')
            .addCls('bar-label')
            .text(label)
            .appTo('#pv-buttons');
    });
};

const userAlive = () => {
    const $hof = dom('#pv-overlay .hof');
    win.clearTimeout(userAliveTimeoutId);
    $hof.show();
    if (isFullscreen) {
        userAliveTimeoutId = win.setTimeout(() => {
            // not while the keyboard is on one of its buttons
            if (!popup && !dom(barPreviews)[0] && !hasFocus(dom('#pv-bottombar')[0])) {
                $hof.hide();
            }
        }, 2000);
    }
};

const next = () => session && session.moveIdx(1);
const prev = () => session && session.moveIdx(-1);

// The panels above the bar, one at a time, by the name of their button.
const popups = {
    checksum: () => checksum.create(session.item),
    photo: () => ({$el: photo.create(photoInfo), stop: () => {}})
};

const closePopup = () => {
    if (popup) {
        const {name, $el, stop} = popup;
        const hadFocus = hasFocus($el[0]);
        stop();
        popup = null;
        dom('#pv-' + name).rm();
        const $button = dom('#pv-bar-' + name).attr('aria-expanded', false);
        if (hadFocus) {
            focus($button[0]);
        }
    }
};

const openPopup = name => {
    closePopup();
    popup = {name, ...popups[name]()};
    dom(`<div id="pv-${name}" class="pv-popup"></div>`).app(popup.$el).appTo('#pv-overlay');
    dom('#pv-bar-' + name).attr('aria-expanded', true);
};

const togglePopup = name => {
    const isOpen = !!popup && popup.name === name;
    isPhotoWanted = name === 'photo' && !isOpen && !!photoInfo;
    if (isOpen) {
        closePopup();
    } else if (session && (name !== 'photo' || photoInfo)) {
        openPopup(name);
    }
    userAlive();
};

const setPhoto = info => {
    photoInfo = info;
    dom('#pv-bar-photo').attr('aria-disabled', !info);
    if (info && isPhotoWanted) {
        openPopup('photo');
    }
};

const loadPhoto = item => {
    const isWanted = () => !!session && session.item === item;
    photo.load(item, isWanted).then(info => {
        if (isWanted()) {
            setPhoto(info);
        }
    });
};

const toggleFullscreen = () => {
    isFullscreen = !isFullscreen;
    store.put(storekey, isFullscreen);

    userAlive();
    updateGui();
};

const dropEvent = ev => {
    ev.stopPropagation();
    ev.preventDefault();
};

// Together with a modifier a key belongs to the browser, like "find".
const hasModifier = ev => ev.ctrlKey || ev.metaKey || ev.altKey;

// Enter opens the link that has the focus, enter and space press a button and
// open and close a list. A player has keys of its own.
const isActivation = ({keyCode, target}) => {
    const el = target.closest && target.closest('#pv-overlay :is(a, summary, [role="button"], audio, video)');
    if (!el) {
        return false;
    }
    if (includes(['AUDIO', 'VIDEO'], el.tagName)) {
        return includes([13, 32, 37, 39], keyCode);
    }
    return keyCode === 13 || keyCode === 32 && el.tagName !== 'A';
};

// Mouse and key events stay in the overlay, but the text of a preview keeps
// their default action. Tab always does, so the focus can't get stuck.
const dropMouseEvent = ev => stopEvent(ev, selectable);
const dropKeyEvent = ev => {
    stopEvent(ev, ev.key === 'Tab' || hasModifier(ev) || isActivation(ev) ? '*' : selectable);
};

const shortcuts = {
    8: prev, // backspace
    13: next, // enter
    27: () => popup ? togglePopup(popup.name) : exit(), // eslint-disable-line no-use-before-define -- esc
    32: next, // space
    37: prev, // left
    39: next, // right
    70: toggleFullscreen // f
};

// The tab key goes around in the preview: behind the last control comes the
// first one.
const keepTab = ev => {
    const stops = dom('#pv-overlay')
        .find('a[href], summary, iframe, audio, video, [tabindex="0"]')
        .map(el => el)
        .filter(el => el.getClientRects().length);
    const active = win.document.activeElement;
    const isOutside = !stops.includes(active);
    const first = stops[0];
    const last = stops[stops.length - 1];
    if (ev.shiftKey && (active === first || isOutside)) {
        ev.preventDefault();
        focus(last);
    } else if (!ev.shiftKey && active === last) {
        ev.preventDefault();
        focus(first);
    }
};

const onKeydown = ev => {
    if (ev.key === 'Tab' && !hasModifier(ev) && !ev.defaultPrevented) {
        userAlive(); // the bar has to be there to get the focus
        keepTab(ev);
        return;
    }
    const action = shortcuts[ev.keyCode];
    if (action && !hasModifier(ev) && !isActivation(ev)) {
        dropEvent(ev);
        action();
    }
};

// Screen readers stay in the preview. "inert" would do that and keep the tab key
// there too, but takes 2 seconds in a folder with 10,000 files.
const hidePage = isHidden => {
    each(dom('#root').children(), el => {
        if (el.id === 'pv-overlay') {
            return;
        }
        if (isHidden) {
            el.setAttribute('aria-hidden', 'true');
        } else {
            el.removeAttribute('aria-hidden');
        }
    });
};

// The keys of a PDF belong to its viewer, the focus can leave it backwards.
const onFocusin = ev => {
    const overlay = dom('#pv-overlay')[0];
    if (!hasFocus(overlay) && ev.target !== win.document) {
        focus(overlay);
    }
};

// The keys scroll a text that has the focus. A button keeps it, to be pressed
// again.
const focusContent = () => {
    if (!hasFocus(dom('#pv-bottombar')[0])) {
        focus(dom(textPreviews)[0] || dom('#pv-overlay')[0]);
    }
};

const enter = () => {
    opener = win.document.activeElement;
    dom('#pv-container').clr();
    dom('#pv-overlay').show();
    dom(win).on('keydown', onKeydown);
    userAlive();
    updateGui();
    focusContent();
    hidePage(true); // the focus must not be in it
    dom(win.document).on('focusin', onFocusin);
};

const showSpinner = (show, src, delay) => {
    win.clearTimeout(spinnerTimeoutId);
    const $spinner = dom('#pv-spinner');

    if (!show) {
        spinnerIsVisible = false;
        $spinner.hide();
        return;
    }

    if (!spinnerIsVisible && delay) {
        spinnerTimeoutId = win.setTimeout(() => showSpinner(true, src), delay);
        return;
    }

    const $back = $spinner.find('.back');
    if (src) {
        $back.attr('src', src).show();
    } else {
        $back.hide();
    }
    spinnerIsVisible = true;
    $spinner.show();
};

const leaveItem = () => {
    const fns = leaveFns;
    leaveFns = [];
    each(fns, fn => fn());
};

const exit = () => {
    closePopup();
    isPhotoWanted = false;
    leaveItem();
    session = null;
    showSpinner(false);
    setLabels([]);
    dom('#pv-container').clr();
    history.leave(); // without the frame, it would be the one that goes back
    dom('#pv-overlay').hide();
    dom(win).off('keydown', onKeydown);
    dom(win.document).off('focusin', onFocusin);
    hidePage(false);
    if (opener) {
        // its row can be gone after a refresh
        focus(opener.isConnected ? opener : dom('#content')[0]);
        opener = null;
    }
};

const findViewer = type => viewers.filter(viewer => includes(viewer.types, type)).pop();

const isUnchecked = item => !!check && !checked.has(item) && check.matches(item);

// Finds out the real type of an item if its name does not tell it.
const checkType = async item => {
    if (isUnchecked(item)) {
        const isType = await check.isType(item).catch(() => false);
        checked.add(item);
        item.type = isType ? check.type : item.type;
    }
};

const Session = (items, idx, options) => {
    const inst = Object.assign(Object.create(Session.prototype), {items, ...options});
    inst.setIdx(idx);
    return inst;
};

Session.prototype = {
    setIdx(idx) {
        this.idx = (idx + this.items.length) % this.items.length;
        this.item = this.items[this.idx];
        closePopup();
        setPhoto(null);
        leaveItem();

        setIndex(this.idx + 1, this.items.length);
        setRawLink(this.item, isFn(this.isDownload) ? this.isDownload(this.item) : this.isDownload);
        setLabels([this.item.label]);
        dom('#pv-overlay').attr('aria-label', this.item.label);

        const item = this.item;
        Promise.resolve()
            .then(() => {
                if (session !== this || item !== this.item) {
                    return null;
                }
                dom('#pv-container').hide().clr();
                showSpinner(true, item.thumbSquare || item.icon, 200);
                return checkType(item).then(() => this.loadChecked(item));
            })
            // a spinner without an end tells nothing
            .catch(() => unsupported(item)) // eslint-disable-line no-use-before-define
            // delay for testing
            // .then(x => new Promise(resolve => setTimeout(() => resolve(x), 1000)))
            .then($content => {
                if ($content && session === this && item === this.item) {
                    dom('#pv-container').clr().app($content).show();
                    showSpinner(false);
                    updateGui();
                    if (dom(barPreviews)[0]) {
                        userAlive(); // the bar was hidden if it took long
                    }
                    focusContent();
                    if (this.hasPhoto) {
                        loadPhoto(item);
                    }
                }
            });
    },

    loadChecked(item) {
        if (session !== this || item !== this.item) {
            return null;
        }
        if (includes(this.types, item.type)) {
            return this.load(item, fn => leaveFns.push(fn));
        }
        // something else after all: go on to the next one in this direction
        this.items.splice(this.idx, 1);
        this.setIdx(this.isBackward ? this.idx - 1 : this.idx);
        return null;
    },

    moveIdx(delta) {
        this.isBackward = delta < 0;
        this.setIdx(this.idx + delta);
        dom('#pv-status').text(`${this.item.label}, ${this.idx + 1}/${this.items.length}`);
    }
};

const open = (item, viewer) => {
    const {types} = viewer;
    const matchedItems = compact(dom('#items .item').map(el => {
        const matchedItem = el._item;
        const type = isUnchecked(matchedItem) ? check.type : matchedItem.type;
        return includes(types, type) ? matchedItem : null;
    }));

    // the same buttons for all of its files, so none of them moves
    if (viewer.hasPhoto) {
        dom('#pv-overlay').addCls('with-photo');
    } else {
        dom('#pv-overlay').rmCls('with-photo');
    }
    session = Session(matchedItems, matchedItems.indexOf(item), viewer);
    enter();
    history.enter(exit);
};

// The link is clicked again when the type is known: without a viewer for it,
// the browser does what it always does.
const checkClicked = (item, link) => {
    if (pending === item) {
        return;
    }
    pending = item;
    checkType(item).then(() => {
        if (pending === item && link.isConnected) {
            link.click();
        }
    });
};

const onClick = (ev, item) => {
    if (isUnchecked(item)) {
        if (!hasModifier(ev) && !ev.shiftKey) {
            ev.preventDefault();
            checkClicked(item, ev.currentTarget);
        }
        return;
    }

    pending = null;
    const viewer = findViewer(item.type);
    if (viewer && viewer.passModifiers && (hasModifier(ev) || ev.shiftKey)) {
        return; // a new tab or a download at once
    }
    if (viewer) {
        ev.preventDefault();
        open(item, viewer);
    }
};

// load(item, onLeave) resolves to the content. It is not told that it is not
// wanted any more, but the function given to onLeave is called when the item is
// left, also before that.
// isDownload: the browser can't show these files itself, true or a function of
// the item; passModifiers: clicks with ctrl, cmd or shift belong to the browser;
// hasPhoto: the files can be photos, with details from the camera
const register = (types, load, adjust, {isDownload = false, passModifiers = false, hasPhoto = false} = {}) => {
    viewers.push({types, load, adjust, isDownload, passModifiers, hasPhoto});
};

const getTypes = () => viewers.flatMap(viewer => viewer.types);

// For files whose name does not tell their type. matches(item) selects them,
// and isType(item) looks into one of them and resolves to whether it is of the
// given type; otherwise it keeps the one it has.
const registerCheck = (matches, type, isType) => {
    check = {matches, type, isType};
};

event.sub('view.changed', added => each(added, item => {
    if (item.$view && (findViewer(item.type) || isUnchecked(item))) {
        item.$view.find('a').on('click', ev => onClick(ev, item));
    }
}));

const init = () => {
    if (!settings.enabled) {
        return;
    }

    dom(overlayTpl)
        .hide()
        .appTo('body')
        .on('keydown', onKeydown)
        .on('mousemove', userAlive)
        .on('mousedown', userAlive)
        .on('click', ev => {
            if (ev.target.id === 'pv-overlay' || ev.target.id === 'pv-container') {
                exit();
            }
        })
        .on('mousedown', dropMouseEvent)
        .on('mousemove', dropMouseEvent)
        .on('keydown', dropKeyEvent)
        .on('keypress', dropKeyEvent);

    if (allsettings.view?.tooltips === false) {
        dom('#pv-bottombar .bar-tip').rm();
    }
    watchScrollbars(dom('#pv-overlay')[0]);
    swipe.watch(dom('#pv-overlay')[0], dom('#pv-container')[0], {
        canMove: () => !!session && session.items.length > 1,
        move: delta => session && session.moveIdx(delta)
    });
    dom('#pv-spinner').hide();
    dom('#pv-prev-area').on('click', prev);
    dom('#pv-next-area').on('click', next);
    asButton(dom('#pv-bar-prev'), 'previous').on('click', prev);
    asButton(dom('#pv-bar-next'), 'next').on('click', next);
    asButton(dom('#pv-bar-close'), 'close').on('click', exit);
    asButton(dom('#pv-bar-fullscreen'), 'fullscreen').on('click', toggleFullscreen);
    asButton(dom('#pv-bar-photo'), 'photoInfo').attr('aria-expanded', false).on('click', () => togglePopup('photo'));
    if (checksum.isEnabled) {
        asButton(dom('#pv-bar-checksum'), 'sumStart').attr('aria-expanded', false).on('click', () => togglePopup('checksum'));
    } else {
        dom('#pv-bar-checksum').rm();
    }

    dom(win)
        .on('resize', updateGui)
        .on('load', updateGui);
};

// Shows other content for the current item.
const replace = $content => {
    dom('#pv-container').clr().app($content);
    win.focus();
    userAlive();
    updateGui();
    focusContent();
};

// Content shown for files that can't be opened (unsupported format or broken
// file): a message, given by the key of its translation, and a download link.
const unsupported = (item, message = 'previewUnsupported') => {
    const $el = dom(unsupportedTpl);
    $el.find('p').addCls('l10n-' + message);
    $el.find('a').attr('href', item.absHref).attr('download', item.label);
    event.pub('l10n.refresh', $el);
    return $el;
};

export default {
    setLabels,
    register,
    registerCheck,
    getTypes,
    unsupported,
    replace,
    exit,
    get item() {
        return session && session.item;
    }
};

init();
