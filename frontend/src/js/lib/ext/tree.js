import util from '../util/index.js';
import event from '../core/event.js';
import location from '../core/location.js';
import resource from '../core/resource.js';
import allsettings from '../core/settings.js';
import store from '../core/store.js';
const {each, filter, map, dom, cmp, naturalCmp, asButton, hasFocus, focus} = util;



const settings = Object.assign({
    enabled: false,
    show: true,
    maxSubfolders: 50,
    naturalSort: false,
    ignorecase: true
}, allsettings.tree);
const itemTpl =
        `<div class="item folder" role="listitem">
            <span class="indicator">
                <img src="${resource.image('tree-indicator')}" alt=""/>
            </span>
            <a>
                <span class="icon"><img src="${resource.icon('folder')}" alt=""/></span>
                <span class="label"></span>
            </a>
        </span>`;
const settingsTpl =
        `<div id="tree-settings" class="block">
            <h1 class="l10n-tree">Tree</h1>
            <div id="view-tree" class="button view">
                <img src="${resource.image('tree-toggle')}" alt=""/>
            </div>
        </div>`;
const storekey = 'ext/tree';


const closestItem = el => {
    while (!el._item && el.parentNode) {
        el = el.parentNode;
    }
    return el._item;
};

const setState = (item, state) => {
    item._treeState = state;
    item._$tree.rmCls('open').rmCls('closed').addCls(state)
        .children()[0].setAttribute('aria-expanded', state === 'open');
};

// the state of the indicator
const treeState = (item, subLen) => {
    if (item.isManaged && !item.isContentFetched) {
        return {true: 'closed', false: 'none'}[item.hasSubfolders] || 'unknown';
    }
    return subLen && item._treeState || 'none';
};

// What the tree shows, as a text. Whether a folder is open does not matter.
const foldersOf = root => {
    const list = item => {
        const subfolders = item.isContentFetched ? filter(item.content, e => e.isFolder()) : [];
        const state = subfolders.length ? 'some' : treeState(item, 0);
        return [item.absHref, item.isManaged, state, map(subfolders, list)];
    };
    return JSON.stringify(list(root));
};

let shown = null; // the root and its folders

const onIndicatorClick = ev => {
    const item = closestItem(ev.target);

    if (item._treeState === 'none') {
        return;
    }
    if (!item.isContentFetched) {
        item.fetchContent().then(() => {
            const hadFocus = hasFocus(item._$tree[0]);
            item._treeState = 'open';
            update(item); // eslint-disable-line no-use-before-define
            shown.folders = foldersOf(shown.root);
            if (hadFocus) {
                // without subfolders there is no arrow any more
                focus(item._$tree.find('[role="button"], a')[0]);
            }
        });
    } else if (item._treeState === 'open') {
        setState(item, 'closed');
    } else if (item._treeState === 'closed') {
        setState(item, 'open');
    }
};

const cmpItems = (item1, item2) => {
    let val1 = item1.label;
    let val2 = item2.label;

    if (settings.ignorecase) {
        val1 = val1.toLowerCase();
        val2 = val2.toLowerCase();
    }

    return settings.naturalSort ? naturalCmp(val1, val2) : cmp(val1, val2);
};

const update = item => {
    const subfolders = item.getSubfolders();
    const subLen = subfolders.length;
    const subMax = settings.maxSubfolders;
    const $html = dom(itemTpl);

    $html.find('.indicator').on('click', onIndicatorClick);
    $html.find('.label').text(item.label).attr('title', item.label);
    location.setLink($html.find('a'), item);

    if (item.isCurrentFolder()) {
        $html.addCls('active').find('a').attr('aria-current', 'page');
    }

    if (!item.isManaged) {
        $html.find('.icon img').attr('src', resource.icon('folder-page'));
    }

    item._treeState = treeState(item, subLen);
    $html.addCls(item._treeState);
    if (item._treeState !== 'none') {
        asButton($html.find('.indicator')).attr('aria-label', item.label).attr('aria-expanded', item._treeState === 'open');
    }

    // subfolders
    if (subLen) {
        const $ul = dom('<div class="content" role="list"></div>').appTo($html);
        subfolders.sort(cmpItems);
        each(subfolders.slice(0, subMax), e => $ul.app(update(e)));
        if (subLen > subMax) {
            $ul.app(`<div class="summary" role="listitem">… ${subLen - subMax} more subfolders</div>`);
        }
    }

    if (item._$tree) {
        item._$tree.rpl($html);
    }

    item._$tree = $html;
    $html[0]._item = item;

    return $html;
};

const fetchTree = item => {
    item._treeState = 'open';
    return item.fetchContent().then(() => {
        if (item.parent) {
            return fetchTree(item.parent);
        }
        return item;
    });
};

const updateSettings = () => {
    if (store.get(storekey)) {
        dom('#view-tree').addCls('active').attr('aria-pressed', true);
        dom('#tree').show();
    } else {
        dom('#view-tree').rmCls('active').attr('aria-pressed', false);
        dom('#tree').hide();
    }
};

const render = root => {
    shown = {root, folders: foldersOf(root)};
    dom('#tree').clr().app(dom('<div role="list"></div>').app(update(root)));
};

const onLocationChanged = item => {
    fetchTree(item).then(root => {
        const hadFocus = hasFocus(dom('#tree')[0]);
        render(root);
        updateSettings();
        if (hadFocus) {
            // the current folder can be one of those that are left out
            focus(dom('#tree .active > a')[0] || dom('#tree a')[0]);
        }
    });
};

// Focuses the link or the arrow that took the place of an old one.
const focusSame = (tree, old) => {
    const item = closestItem(old);
    const row = item && item._$tree[0];
    const control = row && tree.contains(row) && row.querySelector(old.localName === 'a' ? 'a' : '[role="button"], a');
    focus(control || dom('#tree .active > a')[0]);
};

// Folders came or went. The scroll position and the focus stay.
const onLocationRefreshed = folder => {
    if (!shown) {
        return;
    }
    if (foldersOf(shown.root) === shown.folders) {
        return;
    }
    // the first subfolder is shown like those of a folder that is opened
    for (let item = folder; item; item = item.parent) {
        if (item._treeState === 'none') {
            item._treeState = 'open';
        }
    }
    const tree = dom('#tree')[0];
    const {scrollTop} = tree;
    const active = hasFocus(tree) ? global.window.document.activeElement : null;
    render(shown.root);
    tree.scrollTop = scrollTop;
    if (active) {
        focusSame(tree, active);
    }
};

const init = () => {
    if (!settings.enabled) {
        return;
    }

    // in front of the list, for the tab key; the styles place it
    const $tree = dom('<div id="tree" class="l10n_al-tree" role="navigation"></div>').hide();
    const $content = dom('#content');
    if ($content.length) {
        $content[0].parentNode.insertBefore($tree[0], $content[0]);
    } else {
        $tree.appTo('#mainrow');
    }

    asButton(dom(settingsTpl).appTo('#sidebar').find('#view-tree'), 'tree')
        .on('click', ev => {
            store.put(storekey, !store.get(storekey));
            updateSettings();
            event.pub('resize');
            ev.preventDefault();
        });

    // ensure stored value is boolean, otherwise set default
    if (typeof store.get(storekey) !== 'boolean') {
        store.put(storekey, settings.show);
    }
    updateSettings();

    event.sub('location.changed', onLocationChanged);
    event.sub('location.refreshed', onLocationRefreshed);
};

init();
