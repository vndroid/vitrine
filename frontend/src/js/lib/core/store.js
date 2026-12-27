const storekey = '_vitrine';
// Each setting is forgotten 30 days after its last change. The times are stored
// next to the settings; pre.js reads the one of the color scheme, too.
const timesKey = 'until';
const maxAge = 30 * 24 * 60 * 60 * 1000;

// localStorage can be missing or throw (private windows, blocked storage),
// preferences are then only kept in memory
const storage = (() => {
    try {
        const s = global.window.localStorage;
        s.getItem(storekey);
        return s;
    } catch {
        return null;
    }
})();
let memory = {};

const read = key => {
    try {
        const obj = JSON.parse(storage.getItem(key));
        return obj && typeof obj === 'object' ? obj : null;
    } catch {
        return null;
    }
};

const save = obj => {
    memory = obj;
    try {
        if (storage) {
            storage.setItem(storekey, JSON.stringify(obj));
        }
    } catch {/* skip */}
};

const load = () => {
    if (!storage) {
        return memory;
    }
    return read(storekey) || {};
};

const isObject = x => !!x && typeof x === 'object' && !Array.isArray(x);

// Some settings are stored again with every page: that is no change.
const put = (key, value) => {
    const obj = load();
    const until = isObject(obj[timesKey]) ? obj[timesKey] : {};
    if (value === undefined) {
        delete until[key];
    } else if (!until[key] || JSON.stringify(obj[key]) !== JSON.stringify(value)) {
        until[key] = Date.now() + maxAge;
    }
    obj[key] = value;
    obj[timesKey] = until;
    save(obj);
};

const get = key => load()[key];

// Only when the page is loaded, a setting does not change while it is open. Those
// of older versions have no time yet, and the clock can have been wrong.
const expire = () => {
    const {[timesKey]: times, ...stored} = load();
    const obj = {};
    const until = {};
    const now = Date.now();
    Object.keys(stored).forEach(key => {
        const time = isObject(times) && times[key] || now + maxAge;
        if (time > now) {
            obj[key] = stored[key];
            until[key] = Math.min(time, now + maxAge);
        }
    });
    if (Object.keys(stored).length) {
        save({...obj, [timesKey]: until});
    }
};

expire();


export default {
    put,
    get
};
