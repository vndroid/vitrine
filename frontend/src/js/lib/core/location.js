import server from '../server.js';
import allsettings from './settings.js';
import event from './event.js';
import notification from '../view/notification.js';
// Item and location import each other; keep cross-module access inside functions.
import Item from '../model/item.js';

const win = global.window;
const doc = win.document;
const settings = Object.assign({
    fastBrowsing: true,
    unmanagedInNewWindow: true
}, allsettings.view);
const history = settings.fastBrowsing ? win.history : null;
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


const reNotPlain = /%[0-9a-f]{2}|[^\w.~\/-]/gi;
const rePlain = /[\w.~-]/;

let absHref = null;
let isStart = true; // the page has just been loaded for the first folder
const lastRequests = {}; // the number of the last request for each folder


const forceEncoding = href => {
    return reForceEncoding.reduce((nuHref, data) => {
        return nuHref.replace(data[0], data[1]);
    }, href);
};

// "%64" is the same as "d", and "%c3" as "%C3"
const encodeChar = part => {
    const code = part.length === 3 ? parseInt(part.slice(1), 16) : part.charCodeAt(0);
    const char = String.fromCharCode(code);
    return rePlain.test(char) ? char : '%' + code.toString(16).toUpperCase().padStart(2, '0');
};

// The folder of an address, written like the server does it: an address can be
// written in many ways, but the items are looked up by their text.
const encodedHref = href => {
    const {pathname} = new win.URL(href, win.location.href);
    return forceEncoding(pathname.replace(/[^\/]*$/, '').replace(reNotPlain, encodeChar));
};

const getDomain = () => doc.domain;
const getAbsHref = () => absHref;
const getItem = () => Item.get(absHref);
const isCurrent = item => item.absHref === absHref;

// Notes what the answer for a folder is worth. Without a list, everything that is
// known stays.
const setState = (item, jsonItems) => {
    const isList = Array.isArray(jsonItems);
    // every folder that is there comes with its own content, or as one that has
    // a page of its own
    item.isMissing = isList && !jsonItems.length;
    item.hasPage = isList && !item.isMissing && item.isManaged === false;
    item.isOutdated = !isList || item.hasPage;
    item.isLoaded = item.isLoaded || !item.isOutdated;
};

// A visit is counted by the server if the analytics are switched on there; an
// automatic refresh is none.
// Resolves to whether the folder is shown and no later request for it was sent.
const load = isVisit => {
    // another folder may be shown when the answer comes
    const href = absHref;
    const number = Item.nextNumber();
    lastRequests[href] = number;
    const canLeave = isVisit && !isStart;
    isStart = false;

    return server.request({action: 'get', items: {href, what: 1}, visit: !!isVisit}).then(json => {
        // answers can come in another order, this one can be older
        if (lastRequests[href] !== number) {
            return false;
        }
        const items = json && json.items;
        if (Array.isArray(items)) {
            Item.takeOver(items, number, href);
        }
        const item = Item.find(href);
        if (!item) {
            return false; // it was left, and is gone
        }
        setState(item, items);

        if (item.hasPage && canLeave && isCurrent(item)) {
            // the address is that of the folder already
            win.location.reload();
            return false;
        }
        return isCurrent(item);
    });
};

const refresh = isVisit => {
    event.pub('location.beforeRefresh');

    load(isVisit === true).then(isWanted => {
        // the changes of another folder would land in the view of this one
        if (isWanted) {
            event.pub('location.refreshed', getItem());
        }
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
        notification.set(); // the folder before can still be loading
        item.isOutdated = false; // the answer will tell
        event.pub('location.changed', item);
        refresh(true);
    } else {
        notification.set('loading...');
        load(true).then(isWanted => {
            // a later location wins, even if this folder answered last
            if (isWanted) {
                notification.set();
                event.pub('location.changed', getItem());
            }
        });
    }
};

// A new tab, a new window or a download: up to the browser.
const isModified = ev => ev.ctrlKey || ev.metaKey || ev.shiftKey || ev.altKey;

const setLink = ($el, item) => {
    $el.attr('href', item.absHref);

    if (history && item.isFolder()) {
        $el.on('click', ev => {
            // this can change while the link is shown
            if (item.isManaged && !isModified(ev)) {
                setLocation(item.absHref);
                ev.preventDefault();
            }
        });
    }

    if (settings.unmanagedInNewWindow && !item.isManaged) {
        $el.attr('target', '_blank');
    }
};

const onPopState = ev => {
    // the same folder: only a preview was closed
    if (ev.state && ev.state.absHref && ev.state.absHref !== absHref) {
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
