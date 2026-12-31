import util from '../util/index.js';
import event from '../core/event.js';
import resource from '../core/resource.js';
import allsettings from '../core/settings.js';
import announce from '../view/announce.js';
const {each, dom} = util;


const doc = global.window.document;
const settings = Object.assign({
    enabled: false,
    clickndrag: false,
    checkboxes: false
}, allsettings.select);
const selectorTpl =
        `<span class="selector" role="checkbox" tabindex="-1" aria-checked="false">
            <img src="${resource.image('selected')}" alt=""/>
        </span>`;
const $document = dom(doc);
const $html = dom('html');
const $selectionRect = dom('<div id="selection-rect"></div>');
const mmax = Math.max;
const mmin = Math.min;
const mabs = Math.abs;

let dragStartX = 0;
let dragStartY = 0;
let hasOldRects = true;


let checked = [];

const publish = () => {
    const $selected = dom('#items .item.selected');
    each(checked, el => dom(el).find('.selector').attr('aria-checked', false));
    checked = $selected.map(el => el);
    $selected.find('.selector').attr('aria-checked', true);
    event.pub('selection', $selected.map(el => el._item));
};

const announceSelection = () => {
    const $content = dom('<p><span class="l10n-selected">selected</span>: <span class="count"></span></p>');
    $content.find('.count').text(checked.length);
    announce.announce($content);
};

const elRect = el => {
    const $el = dom(el);
    if (!$el.length || $el.isHidden()) {
        return null;
    }
    const rect = $el[0].getBoundingClientRect();
    return {l: rect.left, t: rect.top, r: rect.right, b: rect.bottom};
};

const rectsAreEqual = (r1, r2) => {
    return !!r1 && !!r2 &&
        r1.l === r2.l &&
        r1.t === r2.t &&
        r1.r === r2.r &&
        r1.b === r2.b;
};

// Measures where the rows are: once for each drag, and again when the list
// changes or is scrolled meanwhile. To do it with every move of the mouse is slow
// in large folders.
const updateRects = $items => {
    const isInPlace = el => !el || rectsAreEqual(elRect(el), el._rect);
    if (hasOldRects || !isInPlace($items[0]) || !isInPlace($items[$items.length - 1])) {
        $items.each(el => {
            el._rect = elRect(el);
        });
        hasOldRects = false;
    }
};

const rectsDoOverlap = (rect1, rect2) => {
    if (!rect1 || !rect2) {
        return false;
    }

    const maxLeft = mmax(rect1.l, rect2.l);
    const minRight = mmin(rect1.r, rect2.r);
    const maxTop = mmax(rect1.t, rect2.t);
    const minBottom = mmin(rect1.b, rect2.b);

    return maxLeft <= minRight && maxTop <= minBottom;
};

const getPointer = ev => {
    const content = dom('#content')[0];
    const r = elRect(content);
    const x = ev.pageX - r.l + content.scrollLeft;
    const y = ev.pageY - r.t + content.scrollTop;
    return {x, y};
};

const selectionUpdate = ev => {
    const {x, y} = getPointer(ev);
    const left = mmin(dragStartX, x);
    const top = mmin(dragStartY, y);
    const width = mabs(dragStartX - x);
    const height = mabs(dragStartY - y);
    const isCtrlPressed = ev.ctrlKey || ev.metaKey;

    if (!isCtrlPressed && width < 4 && height < 4) {
        return;
    }

    if (!isCtrlPressed) {
        dom('#items .item').rmCls('selected');
    }

    $html.addCls('drag-select');

    $selectionRect.show().css({
        left: left + 'px',
        top: top + 'px',
        width: width + 'px',
        height: height + 'px'
    });

    const selRect = elRect($selectionRect);
    const $items = dom('#items .item:not(.folder-parent)');
    updateRects($items);

    $items.rmCls('selecting').each(el => {
        if (rectsDoOverlap(selRect, el._rect)) {
            dom(el).addCls('selecting');
        }
    });
};

const selectionEnd = ev => {
    $document
        .off('mousemove', selectionUpdate)
        .off('mouseup', selectionEnd);

    selectionUpdate(ev);
    dom('#items .item.selecting.selected').rmCls('selecting').rmCls('selected');
    dom('#items .item.selecting').rmCls('selecting').addCls('selected');
    publish();

    $html.rmCls('drag-select');
    $selectionRect.hide();

    ev.stopPropagation();
    ev.preventDefault();
};

const selectionStart = ev => {
    // only start on left button, don't block scrollbar
    if (ev.button !== 0 || ev.offsetX >= dom('#content')[0].offsetWidth - 16) {
        return;
    }

    const {x, y} = getPointer(ev);
    dragStartX = x;
    dragStartY = y;
    hasOldRects = true; // resized, sorted, or shown in another view since the last one

    $document
        .on('mousemove', selectionUpdate)
        .on('mouseup', selectionEnd);

    selectionUpdate(ev);
    ev.preventDefault();
};

const closestItem = el => {
    while (!el._item && el.parentNode) {
        el = el.parentNode;
    }
    return el._item;
};

const toggle = item => {
    item.$view.tglCls('selected');
    publish();
    announceSelection();
};

const onSelectorClick = ev => {
    toggle(closestItem(ev.target));
    ev.stopPropagation();
    ev.preventDefault();
};

// The space key selects the row that has the focus. The boxes are left out of
// the order of the tab key, it would need two steps for each row.
const onKeydown = ev => {
    const item = ev.target.parentNode._item;
    if (ev.key !== ' ' || ev.ctrlKey || ev.metaKey || ev.altKey || !item || item.isCurrentParentFolder()) {
        return;
    }
    ev.preventDefault();
    if (!ev.repeat) {
        toggle(item);
    }
};

const addCheckbox = item => {
    if (item.$view && !item.isCurrentParentFolder()) {
        dom(selectorTpl)
            .attr('aria-label', item.label)
            .on('click', onSelectorClick)
            .appTo(item.$view);
    }
};

const onViewChanged = (added, removed) => {
    hasOldRects = true;

    if (settings.checkboxes) {
        each(added, addCheckbox);
    }

    each(removed, item => {
        if (item.$view) {
            item.$view.rmCls('selected');
        }
    });

    publish();
};

const init = () => {
    if (!settings.enabled || !settings.clickndrag && !settings.checkboxes) {
        return;
    }

    event.sub('view.changed', onViewChanged);
    dom('#items').on('keydown', onKeydown);

    if (settings.clickndrag) {
        $selectionRect.hide().appTo('#content');

        dom('#content')
            .on('mousedown', selectionStart)
            .on('drag', ev => ev.preventDefault())
            .on('dragstart', ev => ev.preventDefault());
    }
};


init();
