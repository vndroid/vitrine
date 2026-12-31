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

// A visit is counted by the server if the analytics are switched on there; an
// automatic refresh is none.
const load = isVisit => {
    // another folder may be shown when the answer comes
    const href = absHref;
    return server.request({action: 'get', items: {href, what: 1}, visit: !!isVisit}).then(json => {
        const item = Item.get(href);

        if (json) {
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

const refresh = isVisit => {
    const item = getItem();
    const oldItems = values(item.content);

    event.pub('location.beforeRefresh');

    load(isVisit === true).then(() => {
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
