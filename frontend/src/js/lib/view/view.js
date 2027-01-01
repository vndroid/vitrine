import util from '../util/index.js';
import event from '../core/event.js';
import format from '../core/format.js';
import location from '../core/location.js';
import resource from '../core/resource.js';
import store from '../core/store.js';
import allsettings from '../core/settings.js';
import announce from './announce.js';
import base from './base.js';
const {each, map, filter, includes, difference, intersection, dom, hasFocus, focus} = util;


const modes = ['details', 'grid', 'icons'];
const sizes = [20, 30, 40, 60, 80, 110, 140, 180, 240];
const settings = Object.assign({
    binaryPrefix: false,
    hideFolders: false,
    hideParentFolder: false,
    maxIconSize: null,
    modes,
    setParentFolderLabels: false,
    sizes
}, allsettings.view);
// a copy: the first one in the settings is the default
const sortedSizes = [...settings.sizes].sort((a, b) => a - b);
const checkedModes = intersection(settings.modes, modes);
const storekey = 'view';
const viewTpl =
        `<div id="view">
            <div id="view-note"></div>
            <ul id="items" class="clearfix" role="list">
                <li class="header">
                    <a class="icon"></a>
                    <a class="label" href="#"><span class="l10n-name"/></a>
                    <a class="date" href="#"><span class="l10n-lastModified"/></a>
                    <a class="size" href="#"><span class="l10n-size"/></a>
                </li>
            </ul>
            <div id="view-hint"></div>
        </div>`;
const itemTpl =
        `<li class="item">
            <a>
                <span class="icon square"><img alt=""/></span>
                <span class="icon landscape"><img alt=""/></span>
                <span class="label"></span>
                <span class="date"></span>
                <span class="size"></span>
            </a>
        </li>`;
const $view = dom(viewTpl);
const $items = $view.find('#items');
const $hint = $view.find('#view-hint');
const $note = $view.find('#view-note');


// The smallest and the largest size of each view. A larger grid does not fit
// on a phone.
const limits = {
    details: [20, 80],
    grid: [40, 140],
    icons: [80, 1000]
};

const cropSize = (size, mode) => {
    const [min, max] = limits[mode];
    return Math.min(max, Math.max(min, size));
};

// The size of an icon without a thumbnail. It grows half as fast as its tile:
// a large plain icon would draw more attention than the pictures next to it.
// With a limit it fills the tile up to that.
const iconSize = (tile, mode) => {
    if (settings.maxIconSize) {
        return Math.min(tile, settings.maxIconSize);
    }
    if (mode === 'icons') {
        return Math.round(tile / 2);
    }
    return tile > 40 ? Math.round(40 + (tile - 40) / 2) : tile;
};

const iconStyle = px => `:not(.thumb) {max-width: ${px}px; max-height: ${px}px}`;

const createStyles = size => {
    const dsize = cropSize(size, 'details');
    const gsize = cropSize(size, 'grid');
    const isize = cropSize(size, 'icons');
    const ilsize = Math.round(isize * 4 / 3);
    const important = '!important;';
    const detailsPrefix = `#view.view-details.view-size-${size}`;
    const gridPrefix = `#view.view-grid.view-size-${size}`;
    const iconsPrefix = `#view.view-icons.view-size-${size}`;
    const rules = [
        `${detailsPrefix} .item .label {line-height: ${dsize + 14}px ${important}}`,
        `${detailsPrefix} .item .date {line-height: ${dsize + 14}px ${important}}`,
        `${detailsPrefix} .item .size {line-height: ${dsize + 14}px ${important}}`,
        `${detailsPrefix} .square {width: ${dsize}px ${important} height: ${dsize}px ${important}}`,
        `${detailsPrefix} .square img {width: ${dsize}px ${important} height: ${dsize}px ${important}}`,
        `${detailsPrefix} .square img${iconStyle(iconSize(dsize, 'details'))}`,
        `${detailsPrefix} .label {margin-left: ${dsize + 32}px ${important}}`,
        // placeholder height of rows skipped by content-visibility (the line
        // height, the border is added to it): with another one the rows
        // would move when they are drawn
        `${detailsPrefix} .item {contain-intrinsic-size: auto ${dsize + 14}px}`,

        `${gridPrefix} .item .label {line-height: ${gsize}px ${important}}`,
        `${gridPrefix} .square {width: ${gsize}px ${important} height: ${gsize}px ${important}}`,
        `${gridPrefix} .square img {width: ${gsize}px ${important} height: ${gsize}px ${important}}`,
        `${gridPrefix} .square img${iconStyle(iconSize(gsize, 'grid'))}`,

        `${iconsPrefix} .item {width: ${ilsize}px ${important}}`,
        `${iconsPrefix} .landscape {width: ${ilsize}px ${important} height: ${isize}px ${important}}`,
        `${iconsPrefix} .landscape img {width: ${isize}px ${important} height: ${isize}px ${important}}`,
        `${iconsPrefix} .landscape img${iconStyle(iconSize(isize, 'icons'))}`,
        `${iconsPrefix} .landscape .thumb {width: ${ilsize}px ${important}}`
    ];

    // the selection box in the corner of a tile is 22px high and reaches down
    // to the name in low tiles: long names end in front of it while it is shown
    if (gsize < 60) {
        const shown = '.item:is(:hover, .selected, .selecting, .focused)';
        rules.push(`${gridPrefix} ${shown} a:has(+ .selector) .label {width: 162px; padding-right: 26px}`);
    }

    return rules.join('\n');
};

const addCssStyles = () => {
    const styles = map(sortedSizes, size => createStyles(size));
    dom('<style></style>').text(styles.join('\n')).appTo('head');
};

// The sizes that look different in a view. All sizes beyond a limit look like
// the limit, only the one next to it is left.
const getSizes = mode => {
    const shown = new Map();
    each(sortedSizes, size => {
        const cropped = cropSize(size, mode);
        const other = shown.get(cropped);
        if (other === undefined || Math.abs(size - cropped) < Math.abs(other - cropped)) {
            shown.set(cropped, size);
        }
    });
    return [...shown.values()];
};

// The step of a view for a size. A stored one can be missing in the settings.
const nearestSize = (size, mode) => {
    const distance = s => Math.abs(cropSize(s, mode) - cropSize(size, mode));
    return getSizes(mode).reduce((best, s) => distance(s) < distance(best) ? s : best);
};

// The size at the same place of the slider in another view, which can have
// another number of steps.
const sizeAtSameStep = (size, from, to) => {
    const steps = getSizes(from);
    const others = getSizes(to);
    const place = steps.indexOf(nearestSize(size, from)) / Math.max(1, steps.length - 1);
    return others[Math.round(place * (others.length - 1))];
};

let current = {}; // on the screen

const set = (mode, size) => {
    const stored = store.get(storekey);

    mode = mode || stored && stored.mode;
    size = size || stored && stored.size;
    mode = includes(settings.modes, mode) ? mode : settings.modes[0];
    size = nearestSize(size > 0 ? size : settings.sizes[0], mode);
    current = {mode, size};
    store.put(storekey, current);

    each(checkedModes, m => {
        if (m === mode) {
            $view.addCls('view-' + m);
        } else {
            $view.rmCls('view-' + m);
        }
    });

    each(sortedSizes, s => {
        if (s === size) {
            $view.addCls('view-size-' + s);
        } else {
            $view.rmCls('view-size-' + s);
        }
    });

    event.pub('view.mode.changed', mode, size);
};

const getModes = () => checkedModes;
// Nothing is stored any more if the visitor has just deleted it.
const getStored = () => store.get(storekey) || current;

const getMode = () => getStored().mode;
const setMode = mode => {
    const {mode: from, size} = store.get(storekey) || {};
    set(mode, includes(modes, from) ? sizeAtSameStep(size, from, mode) : null);
};

const getSize = () => getStored().size;
const setSize = size => set(null, size);

const onMouseenter = ev => {
    const item = ev.target._item;
    event.pub('item.mouseenter', item);
};

const onMouseleave = ev => {
    const item = ev.target._item;
    event.pub('item.mouseleave', item);
};

// The focus of the keyboard is like the mouse over a row: it shows the box to
// select it, and the details in the info panel. A class, because ":has()" in
// the styles is slow in large folders.
let focusedItem = null;

const onFocus = ev => {
    if (focusedItem) {
        focusedItem.$view.rmCls('focused');
        event.pub('item.mouseleave', focusedItem);
        focusedItem = null;
    }
    const item = ev.target.parentNode._item;
    if (ev.type === 'focusin' && item && ev.target.matches(':focus-visible')) {
        focusedItem = item;
        item.$view.addCls('focused');
        event.pub('item.mouseenter', item);
    }
};

// What can change while the row is shown, and what the row shows of it.
const setDetails = (el, {time, size}) => {
    const $el = dom(el);
    $el.find('.date').attr('data-time', time).text(format.formatDate(time));
    $el.find('.size').attr('data-bytes', size).text(format.formatSize(size));
    el._details = {time, size};
};

// Its link, its icon and what a click does belong to another kind of folder: one
// that got a page of its own, or lost it.
const isOfOtherKind = ({_item, _isManaged}) => _item.isManaged !== _isManaged;

const hasOldDetails = ({_item, _details}) => _item.time !== _details.time || _item.size !== _details.size;

const createHtml = item => {
    const $html = dom(itemTpl);
    const $a = $html.find('a');
    const $iconImg = $html.find('.icon img');
    const $label = $html.find('.label');

    $html
        .addCls(item.isFolder() ? 'folder' : 'file')
        .on('mouseenter', onMouseenter)
        .on('mouseleave', onMouseleave);

    location.setLink($a, item);

    $label.text(item.label).attr('title', item.label);
    setDetails($html[0], item);
    item.icon = resource.icon(item.type);

    if (item.isFolder() && !item.isManaged) {
        $html.addCls('page');
        item.icon = resource.icon('folder-page');
    }

    if (item.isCurrentParentFolder()) {
        item.icon = resource.icon('folder-parent');
        if (!settings.setParentFolderLabels) {
            $label.addCls('l10n-parentDirectory');
        }
        $html.addCls('folder-parent');
    }
    $iconImg.attr('src', item.icon);
    if (item.isFolder()) {
        // the type of a file is in its name
        $iconImg.addCls('l10n_alt-folder').attr('alt', 'folder');
    }

    item.$view = $html;
    $html[0]._item = item;
    $html[0]._isManaged = item.isManaged;

    return $html;
};

let hint = '';

const checkHint = () => {
    const hasNoItems = $items.find('.item').length === $items.find('.folder-parent').length;

    if (hasNoItems && hint) {
        $hint.show();
    } else {
        $hint.hide();
    }
};

const fragmentOf = items => {
    const fragment = global.window.document.createDocumentFragment();
    each(items, item => fragment.appendChild(createHtml(item)[0]));
    return fragment;
};

// false while the view shows other items than the location's content,
// like search or filter results: a refresh must not change those
let showsLocation = true;

// A row with the focus can go away. The keyboard goes on in the list then,
// not at the top of the page.
const keepFocus = change => {
    const hadFocus = hasFocus($items[0]);
    const {_item: item} = hadFocus && global.window.document.activeElement.closest('.item') || {};
    change();
    if (hadFocus && !hasFocus($items[0])) {
        // it can have a new row
        const row = item && item.$view[0];
        focus(row && row.isConnected ? row.querySelector('a') : base.$content[0]);
    }
};

const setItems = items => keepFocus(() => {
    const removed = map($items.find('.item'), el => el._item);

    $items.find('.item').rm();

    // insert all rows at once: appending them one by one lets the browser
    // update each row's content-visibility state and gets very slow
    $items[0].appendChild(fragmentOf(items));

    base.$content[0].scrollLeft = 0;
    base.$content[0].scrollTop = 0;
    checkHint();
    event.pub('view.changed', items, removed);
});

// An item in both of them gets a new row.
const changeItems = (add, remove) => keepFocus(() => {
    each(remove, item => {
        item.$view.hide().rm();
    });

    $items[0].appendChild(fragmentOf(add));

    checkHint();
    event.pub('view.changed', add, remove);
});

let shownNote = '';

// A line of text above the items, for as long as these are shown. It is
// translated with them (view.changed).
const setNote = (l10nKey = '') => {
    shownNote = l10nKey;
    if (l10nKey) {
        $note.cls('l10n-' + l10nKey);
    } else {
        $note.hide();
    }
};

// The text in the place of the items if there are none; '' if a note tells why.
const setHint = l10nKey => {
    hint = l10nKey;
    if (l10nKey) {
        $hint.cls('l10n-' + l10nKey); // only this one: every class sets the text
    }
    checkHint();
};

// Without an answer of the server nobody knows whether the folder is empty, and
// one that was deleted is not.
const noteOf = folder => {
    if (folder.isOutdated) {
        return 'loadFailed';
    }
    return folder.isMissing ? 'folderGone' : '';
};
const hintOf = (folder, whenEmpty = 'empty') => noteOf(folder) ? '' : whenEmpty;

const itemsOf = folder => {
    const items = [];

    if (folder.parent && !settings.hideParentFolder) {
        items.push(folder.parent);
    }

    each(folder.content, child => {
        if (!(child.isFolder() && settings.hideFolders)) {
            items.push(child);
        }
    });

    return items;
};

let isFirst = true;

const onLocationChanged = item => {
    if (!item) {
        item = location.getItem();
    }

    const items = itemsOf(item);

    setHint(hintOf(item));
    setNote(noteOf(item));
    setItems(items);
    showsLocation = true;
    // the first folder comes with the page, its title is read
    if (!isFirst) {
        announce.announceItems(items, item.label, noteOf(item));
    }
    isFirst = false;
    event.pub('view.location.shown', item);
};

// setItems for other items than the content of the location. The note is the
// name of a text about them, if there is something to say.
const showItems = (items, note = '') => {
    setNote(note);
    setItems(items);
    showsLocation = false;
    event.pub('view.location.hidden');
    announce.announceItems(items, '', note);
};

// The first row that is not above the visible part and stays in the view. The
// rows are in order, so half of them can be left out with every look.
const firstVisibleRow = removed => {
    const rows = $items.find('.item');
    const top = base.$content[0].getBoundingClientRect().top;
    let from = 0;
    let to = rows.length;
    while (from < to) {
        const middle = Math.floor((from + to) / 2);
        if (rows[middle].getBoundingClientRect().bottom > top) {
            to = middle;
        } else {
            from = middle + 1;
        }
    }
    while (from < rows.length && includes(removed, rows[from]._item)) {
        from += 1;
    }
    return rows[from];
};

// Runs a change of the rows. What is on screen stays there when rows above it
// come or go; at the top of the list new rows are to be seen.
const keepPosition = (removed, change) => {
    const content = base.$content[0];
    const row = content.scrollTop > 0 ? firstVisibleRow(removed) : null;
    const top = row && row.getBoundingClientRect().top;
    change();
    if (row) {
        content.scrollTop += row.getBoundingClientRect().top - top;
    }
};

// Makes the rows fit the folder again, after a refresh of it. They are compared
// with what it holds now, not with what it held before the refresh: a search and
// the tree find new items as well, and what has a row must not get another one.
const updateItems = (folder, items, whenEmpty) => {
    const rows = $items.find('.item');
    const shown = map(rows, el => el._item);
    const staying = difference(shown, map(filter(rows, isOfOtherKind), el => el._item));
    const added = difference(items, staying);
    const removed = difference(shown, intersection(staying, items));
    const changed = filter(rows, hasOldDetails);
    const note = noteOf(folder);
    const isNewNote = note !== shownNote;

    const change = () => {
        setHint(hintOf(folder, whenEmpty));
        setNote(note);
        each(changed, el => setDetails(el, el._item));
        changeItems(added, removed); // sorts them, too
    };

    if (added.length || removed.length || changed.length || isNewNote) {
        keepPosition(removed, change);
    } else {
        change();
    }
    if (changed.length) {
        event.pub('view.items.updated', map(changed, el => el._item));
    }
    if (note && isNewNote) {
        announce.announceItems(items, '', note);
    }
};

const onLocationRefreshed = folder => {
    // a filter updates its part of the folder; the results of a search stay
    if (showsLocation) {
        updateItems(folder, itemsOf(folder));
    }
};

const onResize = () => {
    const width = $view[0].offsetWidth;

    $view.rmCls('width-0').rmCls('width-1');
    if (width < 320) {
        $view.addCls('width-0');
    } else if (width < 480) {
        $view.addCls('width-1');
    }
};

const init = () => {
    addCssStyles();
    set();

    $view.appTo(base.$content);
    $items.on('focusin', onFocus).on('focusout', onFocus);
    $hint.hide();
    $note.hide();

    format.setDefaultMetric(settings.binaryPrefix);

    event.sub('location.changed', onLocationChanged);
    event.sub('location.refreshed', onLocationRefreshed);
    event.sub('resize', onResize);
    onResize();
    // the tree and the info panel change the width without a resize
    if (global.window.ResizeObserver) {
        new global.window.ResizeObserver(onResize).observe(base.$content[0]);
    }
};

init();

export default {
    $el: $view,
    setItems: showItems,
    changeItems,
    updateItems,
    setLocation: onLocationChanged,
    setHint,
    getModes,
    getMode,
    setMode,
    getSizes,
    cropSize,
    getSize,
    setSize
};
