import util from '../../util/index.js';
import event from '../../core/event.js';
import format from '../../core/format.js';
import resource from '../../core/resource.js';
import settings from '../../core/settings.js';
import types from '../../core/types.js';
import server from '../../server.js';
import panel from './panel.js';
import preview from './preview.js';
const {dom, each, naturalCmp} = util;


const win = global.window;
const formats = {
    zip: 'ZIP',
    '7z': '7Z',
    rar: 'RAR 4',
    rar5: 'RAR 5'
};
const errors = {
    ERR_AR_ENCRYPTED: 'arErrEncrypted'
};
// how often to ask a server that is busy (18 seconds)
const maxRetries = 10;
// small archives start with all folders open
const maxOpenEntries = 20;
// A crafted archive can have a lot of folders in a single name: deeper ones,
// and all after this number, become a part of the name.
const maxDepth = 40;
const maxFolders = 5000;
// Old zip and rar files do not say how their names are encoded. It depends on
// the system of the one who made them, the language of the page is the best
// guess.
const encodings = {
    'zh-cn': ['gb18030', 'big5'],
    'zh-tw': ['big5', 'gb18030'],
    ja: ['shift_jis'],
    ko: ['euc-kr'],
    bg: ['ibm866'],
    ru: ['ibm866'],
    uk: ['ibm866']
};
// the upper half of code page 437, browsers do not know it
const cp437 = 'ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒáíóúñÑªº¿⌐¬½¼¡«»░▒▓│┤╡╢╖╕╣║╗╝╜╛┐' +
    '└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■\u00a0';
// all characters above ASCII are pairs like in GB 2312 (simplified Chinese)
const reGb2312 = /^(?:[^\x80-\xff]|[\xa1-\xf7][\xa1-\xfe])*$/;
const tpl =
        `<div id="pv-content-pkg" class="ar" tabindex="-1">
            <div class="pkg-head">
                <img class="pkg-icon" alt=""/>
                <div class="pkg-title">
                    <div class="pkg-name"></div>
                    <div class="pkg-version"></div>
                </div>
                <div class="pkg-badges"></div>
            </div>
            <dl class="pkg-fields"></dl>
            <div class="ar-tree"></div>
        </div>`;
const countTpl = '<span><span class="ar-count"></span> <span class="ar-unit"></span></span>';
const folderTpl = '<details><summary></summary><div class="ar-sub"></div></details>';
const rowTpl =
        `<div class="ar-row">
            <img alt=""/>
            <span class="ar-name"></span>
            <span class="ar-size"></span>
            <span class="ar-date"></span>
        </div>`;


const decode = (binary, encoding) => {
    try {
        const bytes = binary.map(str => Uint8Array.from(str, chr => chr.charCodeAt(0)));
        const decoder = new win.TextDecoder(encoding, {fatal: true});
        return bytes.map(b => decoder.decode(b));
    } catch {
        return null; // these bytes are something else
    }
};

// Sets the names that are not UTF-8. They come from one system, so all of
// them have the same encoding.
const decodeNames = (entries, lang) => {
    const raw = entries.filter(entry => entry.raw);
    const binary = raw.map(entry => win.atob(entry.raw));
    let guesses = encodings[lang];
    if (!guesses) {
        guesses = binary.every(str => reGb2312.test(str)) ? ['gb18030'] : [];
    }

    let names = null;
    each(guesses, encoding => {
        names = names || decode(binary, encoding);
    });
    names = names || binary.map(str => str.replace(/[\x80-\xff]/g, chr => cp437[chr.charCodeAt(0) - 128]));
    each(raw, (entry, idx) => {
        entry.name = names[idx];
    });
};

const splitPath = (path, depth) => {
    const parts = path.split('/').filter(part => part && part !== '.');
    return parts.length > depth ? [...parts.slice(0, depth), parts.slice(depth).join('/')] : parts;
};

// Folders do not need an entry of their own. The size is that of all files in
// a folder.
const buildTree = entries => {
    const newFolder = name => ({name, folders: new Map(), files: [], size: 0});
    const root = newFolder('');
    root.count = {files: 0, folders: 0};
    each(entries, entry => {
        const parts = splitPath(entry.name || '', root.count.folders < maxFolders ? maxDepth : 1);
        const name = entry.dir ? null : parts.pop() || '?';
        const size = Math.max(entry.size, 0);
        let folder = root;
        folder.size += size;
        each(parts, part => {
            if (!folder.folders.has(part)) {
                folder.folders.set(part, newFolder(part));
                root.count.folders += 1;
            }
            folder = folder.folders.get(part);
            folder.size += size;
        });
        if (entry.dir) {
            folder.entry = entry;
        } else {
            folder.files.push({name, entry});
            root.count.files += 1;
        }
    });
    return root;
};

const formatTime = entry => {
    if (!entry?.time) {
        return '';
    }
    let date = new Date(entry.time * 1000);
    if (entry.local) {
        // no time zone: show what the clock said where the archive was made
        date = new Date(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate(), date.getUTCHours(), date.getUTCMinutes());
    }
    return format.formatDate(date.getTime());
};

// Everything in an archive is untrusted: it is only ever set as text.
const renderRow = (type, name, size, entry) => {
    const $row = dom(rowTpl);
    $row.find('img').attr('src', resource.icon(type));
    $row.find('.ar-name').text(name);
    $row.find('.ar-size').text(format.formatSize(size));
    $row.find('.ar-date').text(formatTime(entry));
    return $row;
};

const byName = (a, b) => naturalCmp(a.name.toLowerCase(), b.name.toLowerCase());

const renderFolder = ($el, folder, openAll) => {
    const subs = [...folder.folders.values()].sort(byName);
    // most archives have one folder around everything
    const isOnlyOne = subs.length === 1 && !folder.files.length;
    each(subs, sub => {
        const $sub = dom(folderTpl);
        $sub[0].open = openAll || isOnlyOne;
        $sub.find('summary').app(renderRow('folder', sub.name, sub.size, sub.entry));
        renderFolder($sub.find('.ar-sub'), sub, openAll);
        $sub.appTo($el);
    });
    each(folder.files.sort(byName), ({name, entry}) => {
        renderRow(types.getType(name), name, entry.size, entry).appTo($el);
    });
};

const addField = ($el, l10n, value) => {
    $el.find('.pkg-fields')
        .app(dom('<dt></dt>').addCls('l10n-' + l10n))
        .app(dom('<dd></dd>').text(value));
};

const addNote = ($el, l10n) => {
    dom('<div class="ar-note"></div>').addCls('l10n-' + l10n).appTo($el);
};

const addCount = ($el, count, l10n) => {
    if (count) {
        const $count = dom(countTpl);
        $count.find('.ar-count').text(count);
        $count.find('.ar-unit').addCls('l10n-' + l10n);
        $el.find('.pkg-version').app($count);
    }
};

const renderNumber = ($el, list) => {
    const $tree = $el.find('.ar-tree').addCls('ar-many');
    if (list.total) {
        const total = list.total.toLocaleString();
        dom('<div class="ar-number"></div>').text(list.more ? '> ' + total : total).appTo($tree);
    }
    dom('<div class="l10n-arTooMany"></div>').appTo($tree);
};

const renderEntries = ($el, list) => {
    const entries = list.entries || [];
    const $tree = $el.find('.ar-tree');
    decodeNames(entries, dom('#langs')[0]?.value);
    const root = buildTree(entries);
    addCount($el, root.count.files, 'files');
    addCount($el, root.count.folders, 'folders');
    if (entries.some(entry => entry.enc)) {
        dom('<span class="l10n-arPassword"></span>').appTo($el.find('.pkg-badges'));
    }
    addField($el, 'arUnpacked', format.formatSize(root.size));
    renderFolder($tree, root, entries.length <= maxOpenEntries);
    if (!entries.length) {
        $tree.addCls('ar-many').app(dom('<div class="l10n-empty"></div>'));
    }
    if (list.more) {
        addNote($el, 'arIncomplete');
    }
};

const render = (item, list) => {
    const $el = dom(tpl);
    $el.find('.pkg-icon').attr('src', item.icon);
    $el.find('.pkg-name').text(item.label);
    dom('<span></span>').text(formats[list.format] || list.format).appTo($el.find('.pkg-badges'));
    addField($el, 'size', format.formatSize(item.size));
    if (!list.entries && (list.total || list.more)) {
        renderNumber($el, list);
    } else {
        renderEntries($el, list);
    }
    if (list.volume) {
        addNote($el, 'arVolume');
    }
    event.pub('l10n.refresh', $el);
    return $el;
};

const load = item => {
    const query = {action: 'get', ar: item.absHref};
    return server.requestPatiently(query, () => preview.item === item, maxRetries).then(json => {
        return json?.ar ? render(item, json.ar) : preview.unsupported(item, panel.messageOf(json, errors, 'arErrFormat'));
    });
};

if (settings.preview?.enabled !== false && settings['preview-ar']?.enabled) {
    preview.register(['ar-7z', 'ar-rar', 'ar-zip'], load, panel.adjust, {isDownload: true});
}
