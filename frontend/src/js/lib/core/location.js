import util from '../util/index.js';
import server from '../server.js';
import allsettings from './settings.js';
import event from './event.js';
import notification from '../view/notification.js';
// Item and location import each other; keep cross-module access inside functions.
import Item from '../model/item.js';

const {each, values, difference} = util;

const win = global.window;
const doc = win.document;
const settings = Object.assign({
    fastBrowsing: true,
    unmanagedInNewWindow: true
}, allsettings.view);
const history = settings.fastBrowsing ? win.history : null;
const reUriToPathname = /^.*:\/\/[^\/]*|[^\/]*$/g;
const reForceEncoding = [
    [/\/+/g, '/'],
    [/ /g, '%20'],
    [/!/g, '%21'],
    [/#/g, '%23'],
    [/\$/g, '%24'],
    [/&/g, '%26'],
    [/'/g, '%27'],
    [/\(/g, '%28'],
    [/\)/g, '%29'],
    [/\*/g, '%2A'],
    [/\+/g, '%2B'],
    [/\,/g, '%2C'],
    [/:/g, '%3A'],
    [/;/g, '%3B'],
    [/\=/g, '%3D'],
    [/\?/g, '%3F'],
    [/@/g, '%40'],
    [/\[/g, '%5B'],
    [/\]/g, '%5D']
];


let absHref = null;


const forceEncoding = href => {
    return reForceEncoding.reduce((nuHref, data) => {
        return nuHref.replace(data[0], data[1]);
    }, href);
};

const uriToPathname = uri => {
    return uri.replace(reUriToPathname, '');
};

const hrefsAreDecoded = (() => {
    const testpathname = '/a b';
    const a = doc.createElement('a');

    a.href = testpathname;
    return uriToPathname(a.href) === testpathname;
})();

const encodedHref = href => {
    const a = doc.createElement('a');
    let location;

    a.href = href;
    location = uriToPathname(a.href);

    if (hrefsAreDecoded) {
        location = encodeURIComponent(location).replace(/%2F/ig, '/');
    }

    return forceEncoding(location);
};

const getDomain = () => doc.domain;
const getAbsHref = () => absHref;
const getItem = () => Item.get(absHref);
const isCurrent = item => item.absHref === absHref;

// The custom header and footer come with the items: an answer of their own
// would move the list after it is shown.
const load = withCustom => {
    // another folder may be shown when the answer comes
    const href = absHref;
    const query = {action: 'get', items: {href, what: 1}};
    if (withCustom && allsettings.custom?.enabled) {
        query.custom = href;
    }
    return server.request(query).then(json => {
        const item = Item.get(href);

        if (json) {
            if (query.custom) {
                item.custom = json.custom;
            }
            const found = {};

            each(json.items, jsonItem => {
                const e = Item.get(jsonItem);
                found[e.absHref] = true;
            });

            each(item.content, e => {
                if (!found[e.absHref]) {
                    Item.remove(e.absHref);
                }
            });
        }

        return item;
    });
};

const refresh = withCustom => {
    const item = getItem();
    const oldItems = values(item.content);

    event.pub('location.beforeRefresh');

    load(withCustom).then(() => {
        // the folder was left while loading: its changes would land in
        // the view of another folder
        if (!isCurrent(item)) {
            return;
        }
        const newItems = values(item.content);
        const added = difference(newItems, oldItems);
        const removed = difference(oldItems, newItems);

        event.pub('location.refreshed', item, added, removed);
    });
};

const setLocation = (newAbsHref, keepBrowserUrl) => {
    event.pub('location.beforeChange');

    newAbsHref = encodedHref(newAbsHref);

    if (absHref !== newAbsHref) {
        absHref = newAbsHref;

        if (history) {
            if (keepBrowserUrl) {
                history.replaceState({absHref}, '', absHref);
            } else {
                history.pushState({absHref}, '', absHref);
            }
        }
    }

    const item = getItem();
    if (item.isLoaded) {
        event.pub('location.changed', item);
        refresh(true);
    } else {
        notification.set('loading...');
        load(true).then(() => {
            item.isLoaded = true;
            // a later location wins, even if this folder answered last
            if (!isCurrent(item)) {
                return;
            }
            notification.set();
            event.pub('location.changed', item);
        });
    }
};

const setLink = ($el, item) => {
    $el.attr('href', item.absHref);

    if (history && item.isFolder() && item.isManaged) {
        $el.on('click', ev => {
            setLocation(item.absHref);
            ev.preventDefault();
            return false;
        });
    }

    if (settings.unmanagedInNewWindow && !item.isManaged) {
        $el.attr('target', '_blank');
    }
};

const onPopState = ev => {
    if (ev.state && ev.state.absHref) {
        setLocation(ev.state.absHref, true);
    }
};


win.onpopstate = history ? onPopState : null;


export default {
    forceEncoding,
    getDomain,
    getAbsHref,
    getItem,
    setLocation,
    refresh,
    setLink
};
