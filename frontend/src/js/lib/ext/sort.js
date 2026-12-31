import util from '../util/index.js';
import event from '../core/event.js';
import resource from '../core/resource.js';
import allsettings from '../core/settings.js';
import store from '../core/store.js';
const {each, toArray, isStr, dom, cmp, naturalCmp, asButton, hasFocus, focus} = util;


const settings = Object.assign({
    enabled: false,
    column: 0,
    reverse: false,
    ignorecase: true,
    natural: false,
    folders: 0
}, allsettings.sort);
const storekey = 'ext/sort';
const tpl = `<img src="${resource.image('sort')}" class="sort" alt=""/>`;

const getTypeOrder = item => item.isFolder() ? settings.folders : 1;
const columnProps = {0: 'label', 1: 'time', 2: 'size'};
const columnClasses = {0: 'label', 1: 'date', 2: 'size'};


const cmpFn = (prop, reverse, ignorecase, natural) => {
    return (el1, el2) => {
        const item1 = el1._item;
        const item2 = el2._item;

        let res = getTypeOrder(item1) - getTypeOrder(item2);
        if (res !== 0) {
            return res;
        }

        let val1 = item1[prop];
        let val2 = item2[prop];

        if (isNaN(val1) || isNaN(val2)) {
            val1 = String(val1);
            val2 = String(val2);

            if (ignorecase) {
                val1 = val1.toLowerCase();
                val2 = val2.toLowerCase();
            }
        }

        res = natural ? naturalCmp(val1, val2) : cmp(val1, val2);
        return reverse ? -res : res;
    };
};

// Puts the rows in order, but leaves the ones alone that are already: a click
// is lost if its row is taken out between press and release, for example by
// an automatic refresh.
const moveRows = (rows, fn, added) => {
    const isAdded = new Set(added.map(item => item.$view[0]));
    const sorted = rows.slice().sort(fn);
    const old = rows.filter(el => !isAdded.has(el));
    const oldSorted = sorted.filter(el => !isAdded.has(el));
    const staying = new Set(old.every((el, i) => el === oldSorted[i]) ? old : []);
    const $items = dom('#items')[0];
    const active = hasFocus($items) ? global.window.document.activeElement : null;

    // move neighbors in one go, see view.js
    let fragment = global.window.document.createDocumentFragment();
    sorted.forEach(el => {
        if (!staying.has(el)) {
            fragment.appendChild(el);
        } else if (fragment.firstChild) {
            $items.insertBefore(fragment, el);
            fragment = global.window.document.createDocumentFragment();
        }
    });
    $items.appendChild(fragment);

    // a row that is moved loses the focus
    if (active && !hasFocus($items)) {
        focus(active);
    }
};

const sortItems = (column, reverse, added = []) => {
    const $headers = dom('#items li.header a');
    const $header = dom('#items li.header a.' + columnClasses[column]);
    const fn = cmpFn(columnProps[column], reverse, settings.ignorecase, settings.natural);

    const order = reverse ? 'descending' : 'ascending';
    $headers.rmCls('ascending').rmCls('descending');
    $header.addCls(order);
    // the image is only shown in the column that gives the order
    $header.find('.sort').attr('class', 'sort l10n_alt-' + order).attr('alt', order);
    event.pub('l10n.refresh', $header);

    moveRows(toArray(dom('#items .item:not(.folder-parent)')), fn, added);
};

// The choice of the visitor, or the default. Older versions stored the default,
// too, but with a number for the column.
const getOrder = () => {
    const order = store.get(storekey);
    return order && isStr(order.column) && columnProps[order.column] ? order : settings;
};

const onContentChanged = added => {
    const {column, reverse} = getOrder();
    sortItems(column, reverse, added);
};

const addToggles = () => {
    const $header = dom('#items li.header');

    each(columnClasses, (cls, idx) => {
        const pos = idx === '0' ? 'app' : 'pre';
        asButton($header.find('a.' + cls)[pos](tpl))
            .on('click', ev => {
                const reverse = dom(ev.currentTarget).hasCls('ascending');
                store.put(storekey, {column: idx, reverse});
                sortItems(idx, reverse);
                ev.preventDefault();
            });
    });
};

const init = () => {
    if (!settings.enabled) {
        return;
    }

    addToggles();
    event.sub('view.changed', onContentChanged);
};


init();
