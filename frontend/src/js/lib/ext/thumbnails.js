import util from '../util/index.js';
import server from '../server.js';
import event from '../core/event.js';
import allsettings from '../core/settings.js';
import store from '../core/store.js';
import base from '../view/base.js';
import view from '../view/view.js';
const {each, map, includes, isStr} = util;


const win = global.window;
const settings = Object.assign({
    enabled: false,
    img: ['img-bmp', 'img-gif', 'img-ico', 'img-jpg', 'img-png'],
    mov: ['vid-avi', 'vid-flv', 'vid-mkv', 'vid-mov', 'vid-mp4', 'vid-mpg', 'vid-webm'],
    doc: ['x-pdf', 'x-ps'],
    delay: 1,
    size: 100,
    exif: false,
    chunksize: 20
}, allsettings.thumbnails);
const infoSettings = Object.assign({enabled: false}, allsettings.info);
const infoStorekey = 'ext/info';

const square = {ratio: 1, key: 'thumbSquare', selector: '.icon.square img'};
const landscape = {ratio: 4 / 3, key: 'thumbRational', selector: '.icon.landscape img'};

// thumbable items currently in the view
const shown = new Set();
// item -> Set of variants already requested, so each thumb is asked for once
const requested = new WeakMap();
// item -> the version of the file that its thumbs belong to
const versions = new WeakMap();
let queue = [];
let flushTimeoutId = null;
let requestChain = Promise.resolve();
// items are only requested once they scroll into (or near) the viewport
let observer = null;


const getType = item => {
    if (includes(settings.img, item.type)) {
        return 'img';
    } else if (includes(settings.mov, item.type)) {
        return 'mov';
    } else if (includes(settings.doc, item.type)) {
        return 'doc';
    }
    return null;
};

// "icons" shows the landscape icon, "details" and "grid" the square one;
// the info sidebar shows the landscape thumb of the hovered item
const neededVariants = () => {
    if (view.getMode() === 'icons') {
        return [landscape];
    }
    return infoSettings.enabled && store.get(infoStorekey) ? [square, landscape] : [square];
};

const setThumb = (item, variant, src) => {
    item[variant.key] = src;
    item.$view.find(variant.selector).addCls('thumb').attr('src', src);
};

// There is no thumb for the new version of a file: shows the icon again.
const removeOldThumb = (item, variant) => {
    const $img = item.$view.find(variant.selector);
    if ($img.hasCls('thumb')) {
        $img.rmCls('thumb').attr('src', item.icon);
    }
};

// Forgets the thumbs of a file that has changed. On the screen they stay until
// there is an answer for the new ones.
const checkVersion = item => {
    const version = `${item.time} ${item.size}`;
    if (versions.get(item) !== version) {
        versions.set(item, version);
        requested.set(item, new Set());
        each([square, landscape], variant => {
            item[variant.key] = null;
        });
    }
};

const missingVariants = item => {
    const done = requested.get(item);
    return neededVariants().filter(variant => !item[variant.key] && !(done && done.has(variant)));
};

// No connection, or the error page of a proxy: neither thumbs nor an error of
// the API.
const isLost = json => !json || !json.thumbs && !isStr(json.err);

const requestQueue = (queued, retryDelay = 1000) => {
    // drop requests for items that left the view while waiting to be sent
    const isShown = req => shown.has(req.item);
    each(queued.filter(req => !isShown(req)), req => requested.get(req.item).delete(req.variant));
    const reqs = queued.filter(isShown);
    if (!reqs.length) {
        return Promise.resolve();
    }

    const thumbs = map(reqs, req => {
        return {
            type: req.type,
            href: req.item.absHref,
            width: Math.round(settings.size * req.variant.ratio),
            height: settings.size
        };
    });

    return server.requestPatiently({action: 'get', thumbs}, () => reqs.some(isShown)).then(json => {
        if (json && json.err === 'ERR_BUSY') {
            // all of them left the view meanwhile
            return requestQueue(reqs);
        }
        if (isLost(json)) {
            // the others go on meanwhile
            win.setTimeout(() => {
                requestChain = requestChain.then(() => requestQueue(reqs, Math.min(retryDelay * 2, 30000)));
            }, retryDelay);
            return null;
        }
        const srcs = json && json.thumbs || [];
        each(srcs.length ? reqs.slice(0, srcs.length) : reqs, (req, idx) => {
            if (srcs[idx] && req.item.$view) {
                setThumb(req.item, req.variant, srcs[idx]);
            } else if (req.item.$view) {
                removeOldThumb(req.item, req.variant);
            }
        });
        // The server answers with fewer when they take it too long. No answer
        // at all means that it will not create them.
        return srcs.length ? requestQueue(reqs.slice(srcs.length)) : null;
    });
};

const flush = () => {
    const reqs = queue;
    queue = [];

    const chunksize = settings.chunksize;
    for (let i = 0; i < reqs.length; i += chunksize) {
        const chunk = reqs.slice(i, i + chunksize);
        requestChain = requestChain.then(() => requestQueue(chunk));
    }
};

const queueItem = item => {
    const type = getType(item);
    if (!type || !shown.has(item)) {
        return;
    }

    each(missingVariants(item), variant => {
        requested.get(item).add(variant);
        queue.push({type, item, variant});
    });

    if (queue.length && flushTimeoutId === null) {
        flushTimeoutId = win.setTimeout(() => {
            flushTimeoutId = null;
            flush();
        }, settings.delay);
    }
};

const watchItem = item => {
    if (missingVariants(item).length) {
        if (observer) {
            observer.observe(item.$view[0]);
        } else {
            queueItem(item);
        }
    }
};

const onViewChanged = (added, removed) => {
    each(removed || [], item => {
        shown.delete(item);
        if (observer && item.$view) {
            observer.unobserve(item.$view[0]);
        }
    });

    each(added || [], item => {
        if (getType(item)) {
            shown.add(item);
            checkVersion(item);
            // thumbs fetched earlier (e.g. before leaving and re-entering the folder)
            each([square, landscape], variant => {
                if (item[variant.key]) {
                    setThumb(item, variant, item[variant.key]);
                }
            });
            watchItem(item);
        }
    });
};

const onItemsUpdated = items => {
    each(items.filter(item => shown.has(item)), item => {
        checkVersion(item);
        watchItem(item);
    });
};

// the needed variants change with the view mode and the info sidebar toggle
const onNeedsChanged = () => {
    shown.forEach(watchItem);
};

const init = () => {
    if (!settings.enabled) {
        return;
    }

    if (win.IntersectionObserver) {
        observer = new win.IntersectionObserver(entries => {
            each(entries, entry => {
                if (entry.isIntersecting) {
                    observer.unobserve(entry.target);
                    queueItem(entry.target._item);
                }
            });
        }, {root: base.$content[0], rootMargin: '200px 0px'});
    }

    event.sub('view.changed', onViewChanged);
    event.sub('view.items.updated', onItemsUpdated);
    event.sub('view.mode.changed', onNeedsChanged);
    // the info sidebar publishes "resize" when toggled
    event.sub('resize', onNeedsChanged);
};


init();
