import util from '../util/index.js';
import server from '../server.js';
import location from '../core/location.js';
import settings from '../core/settings.js';
import types from '../core/types.js';
const {keys, values, each, filter, sortBy, isStr, isNum} = util;


const reEndsWithSlash = /\/$/;
const reSplitPath = /^(.*\/)([^\/]+\/?)$/;
const cache = {};
let lastNumber = 0; // of the requests for items


const startsWith = (sequence, part) => isStr(sequence) && sequence.startsWith(part);

const createLabel = sequence => {
    sequence = sequence.replace(reEndsWithSlash, '');
    try {
        sequence = decodeURIComponent(sequence);
    } catch {/* skip */}
    return sequence;
};

const splitPath = sequence => {
    if (sequence === '/') {
        return {
            parent: null,
            name: '/'
        };
    }

    const match = reSplitPath.exec(sequence);
    if (!match) {
        return null;
    }

    const split = {
        parent: match[1],
        name: match[2]
    };

    if (split.parent && !startsWith(split.parent, settings.rootHref)) {
        split.parent = null;
    }
    return split;
};

// The folder that is shown and those above it. Only an answer for the shown one
// tells that it is gone.
const isOnPath = item => item.isFolder() && startsWith(location.getAbsHref(), item.absHref);

const removeContent = (item, isOld) => {
    // an earlier answer can still be on its way
    item.contentNumber = item.number;
    each(filter(values(item.content), child => isOld(child) && !isOnPath(child)), child => {
        removeItem(child.absHref); // eslint-disable-line no-use-before-define
    });
};

// What the server says about subfolders of a folder whose content is known, but
// from an earlier answer.
const checkSubfolders = (item, hasSubfolders) => {
    if (!hasSubfolders) {
        removeContent(item, child => child.isFolder());
    } else if (!item.getSubfolders().length) {
        item.isContentFetched = false;
    }
};

// what the server says about folders
const setFolder = (item, {managed, fetched, sub}) => {
    // not in every answer, search results don't have "sub"
    if (typeof managed === 'boolean') {
        item.isManaged = managed;
    }
    if (managed === false) {
        // it has a page of its own, nobody gets a list of its content
        item.isContentFetched = false;
        item.isLoaded = false;
        removeContent(item, () => true);
    }
    // Only the server knows. Some of its content can be there already, from a
    // search or because it is on the way to another folder.
    if (fetched) {
        item.isContentFetched = true;
    }
    if (typeof sub === 'boolean') {
        item.hasSubfolders = sub;
        if (item.isContentFetched) {
            checkSubfolders(item, sub);
        }
    }
};

const setDetails = (item, options) => {
    if (isNum(options.time)) {
        item.time = options.time;
    }
    if (isNum(options.size)) {
        item.size = options.size;
    }
    setFolder(item, options);
};

// The name of an item in the cache, null if the page can't show it.
const hrefOf = options => {
    const href = options && isStr(options.href) ? location.forceEncoding(options.href) : null;
    return startsWith(href, settings.rootHref) ? href : null;
};

const getItem = options => {
    options = isStr(options) ? {href: options} : options;
    const href = hrefOf(options);
    if (!href) {
        return null;
    }
    const item = cache[href] || Item(href); // eslint-disable-line no-use-before-define
    setDetails(item, options);
    return item;
};

// An item that is known, null for others.
const findItem = absHref => cache[location.forceEncoding(absHref)] || null;

const removeItem = absHref => {
    absHref = location.forceEncoding(absHref);

    const item = cache[absHref];

    if (item) {
        delete cache[absHref];
        if (item.parent) {
            delete item.parent.content[item.absHref];
        }
        each(item.content, child => {
            removeItem(child.absHref);
        });
    }
};

// Answers can come in another order than they were asked for, and the one for a
// folder also has the content of those above it. So every request for items gets
// a number, and what is known from a later one stays.
const nextNumber = () => {
    lastNumber += 1;
    return lastNumber;
};

// Whether a later answer did not have this item any more.
const isGone = (href, number) => {
    const {parent} = splitPath(href) || {};
    if (cache[href] || !parent) {
        return false;
    }
    return cache[parent] ? cache[parent].contentNumber > number : isGone(parent, number);
};

const takeItem = (jsonItem, number) => {
    const href = hrefOf(jsonItem);
    if (!href || isGone(href, number)) {
        return null;
    }
    const item = cache[href] || Item(href); // eslint-disable-line no-use-before-define
    if (!(item.number > number)) {
        item.number = number;
        setDetails(item, jsonItem);
    }
    return item;
};

// Takes over the items of an answer: the whole content of the folder that was
// asked for, if there is one, and of all others that come with theirs. Returns
// the items that are still there.
const takeOver = (jsonItems, number, absHref = null) => {
    const found = new Set();
    const listed = new Map(); // and whether the answer has the content

    each(jsonItems, jsonItem => {
        const item = takeItem(jsonItem, number);
        if (item) {
            found.add(item);
            if (jsonItem.fetched) {
                listed.set(item, true);
            }
        }
    });

    const folder = absHref && findItem(absHref);
    const isLatest = folder && !(folder.number > number);
    if (isLatest) {
        folder.number = number;
        listed.set(folder, listed.has(folder));
    }
    listed.forEach((isFetched, item) => {
        if (!(item.contentNumber > number)) {
            removeContent(item, child => !found.has(child));
            item.contentNumber = number;
            item.isContentFetched = item.isContentFetched || isFetched;
        }
    });
    // it does not exist any more
    if (isLatest && !found.size && !isOnPath(folder)) {
        removeItem(folder.absHref);
    }
    return [...found];
};

// Resolves to the items of the answer: the content of the folder, of those above
// it, and these folders.
const requestContent = async absHref => {
    const number = nextNumber();
    const json = await server.request({action: 'get', items: {href: absHref, what: 1}});
    return json && Array.isArray(json.items) ? takeOver(json.items, number, absHref) : [];
};

const fetchContent = async absHref => {
    const item = getItem(absHref);

    if (!item.isContentFetched) {
        await requestContent(item.absHref);
    }
    return item;
};


const Item = absHref => {
    const split = splitPath(absHref);

    const inst = Object.assign(Object.create(Item.prototype), {
        absHref,
        type: types.getType(absHref),
        label: createLabel(absHref === '/' ? location.getDomain() : split.name),
        time: null,
        size: null,
        parent: null,
        isManaged: null,
        hasSubfolders: null, // before the content is fetched, null if not known
        content: {}
    });

    cache[absHref] = inst;

    if (split.parent) {
        inst.parent = getItem(split.parent);
        inst.parent.content[inst.absHref] = inst;
    }

    return inst;
};

Item.prototype = {
    constructor: Item,

    isFolder() {
        return reEndsWithSlash.test(this.absHref);
    },

    isCurrentFolder() {
        return this.absHref === location.getAbsHref();
    },

    isInCurrentFolder() {
        return !!this.parent && this.parent.isCurrentFolder();
    },

    isCurrentParentFolder() {
        const item = getItem(location.getAbsHref());
        return !!item && this === item.parent;
    },

    isDomain() {
        return this.absHref === '/';
    },

    isRoot() {
        return this.absHref === settings.rootHref;
    },

    isEmpty() {
        return keys(this.content).length === 0;
    },

    fetchContent() {
        return fetchContent(this.absHref);
    },

    requestContent() {
        return requestContent(this.absHref);
    },

    getCrumb() {
        let item = this; // eslint-disable-line consistent-this
        const crumb = [item];

        while (item.parent) {
            item = item.parent;
            crumb.unshift(item);
        }

        return crumb;
    },

    getSubfolders() {
        return sortBy(filter(this.content, item => {
            return item.isFolder();
        }), item => {
            return item.label.toLowerCase();
        });
    },

    getStats() {
        let folders = 0;
        let files = 0;

        each(this.content, item => {
            if (item.isFolder()) {
                folders += 1;
            } else {
                files += 1;
            }
        });

        let depth = 0;
        let item = this; // eslint-disable-line consistent-this

        while (item.parent) {
            depth += 1;
            item = item.parent;
        }

        return {
            folders,
            files,
            depth
        };
    }
};


export default {
    get: getItem,
    find: findItem,
    remove: removeItem,
    nextNumber,
    takeOver
};
