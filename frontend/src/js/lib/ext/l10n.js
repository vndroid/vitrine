import util from '../util/index.js';
import server from '../server.js';
import event from '../core/event.js';
import format from '../core/format.js';
import langs from '../core/langs.js';
import allsettings from '../core/settings.js';
import store from '../core/store.js';
const {each, isStr, dom} = util;


const win = global.window;
const settings = Object.assign({
    enabled: false,
    lang: 'en',
    useBrowserLang: true
}, allsettings.l10n);
const defaultTranslations = {
    isoCode: 'en',
    lang: 'english',

    dateFormat: 'YYYY-MM-DD HH:mm',
    details: 'details',
    download: 'download',
    previewUnsupported: 'The browser can\'t open this file.',
    empty: 'empty',
    files: 'files',
    filter: 'filter',
    folders: 'folders',
    grid: 'grid',
    icons: 'icons',
    language: 'Language',
    lastModified: 'Last modified',
    name: 'Name',
    noMatch: 'no match',
    parentDirectory: 'Parent Directory',
    search: 'search',
    size: 'Size',
    tree: 'Tree',
    view: 'View',
    appearance: 'Appearance',
    info: 'Info',

    menu: 'menu',
    breadcrumb: 'path',
    skipToContent: 'skip to the content',
    folder: 'folder',
    selected: 'selected',
    ascending: 'ascending',
    descending: 'descending',
    schemeAuto: 'auto',
    schemeLight: 'light',
    schemeDark: 'dark',

    close: 'close',
    fullscreen: 'full screen',
    next: 'next',
    previous: 'previous',
    openInTab: 'open in a new tab',

    pkgLicense: 'License',
    pkgHomepage: 'Homepage',
    pkgMaintainer: 'Maintainer',
    pkgVendor: 'Vendor',
    pkgSection: 'Section',
    pkgPriority: 'Priority',
    pkgSource: 'Source',
    pkgBuilt: 'Built',
    pkgSize: 'Package size',
    pkgInstalledSize: 'Installed size',
    pkgCompression: 'Compression',
    pkgRequires: 'Requires',
    pkgDepends: 'Depends',
    pkgPreDepends: 'Pre-Depends',
    pkgRecommends: 'Recommends',
    pkgSuggests: 'Suggests',
    pkgSupplements: 'Supplements',
    pkgEnhances: 'Enhances',
    pkgProvides: 'Provides',
    pkgConflicts: 'Conflicts',
    pkgBreaks: 'Breaks',
    pkgObsoletes: 'Obsoletes',
    pkgReplaces: 'Replaces',
    pkgInstallIf: 'Install if',
    pkgNote: 'Read from the package itself, the signature is not verified.',
    pkgErrFormat: 'This package can\'t be read.',
    pkgErrVersion: 'This version of the apk format is not supported.',
    pkgErrAndroid: 'This is an Android app, not a Linux package.',

    previewNone: 'There is no preview for this type of file.',
    sumStart: 'calculate the SHA-256',
    sumWorking: 'Calculating ...',
    sumCopy: 'Copy',
    sumCopied: 'Copied',
    sumCheck: 'Run this in the folder of the downloaded file and compare the result:',
    sumSame: 'The checksum matches the one in this file:',
    sumOther: 'The checksum differs from the one in this file:',
    sumNote: 'The same value means that the download is complete. It does not prove who made the file.',
    sumBusy: 'The server is busy, try again later.',
    sumChanged: 'The file changed in the meantime, try again.',
    sumFailed: 'The checksum can\'t be calculated.',

    photoInfo: 'photo details',
    photoCamera: 'Camera',
    photoLens: 'Lens',
    photoTaken: 'Taken',
    photoAperture: 'Aperture',
    photoExposure: 'Shutter speed',
    photoFocal: 'Focal length',
    photoFocal35: '35 mm equivalent',
    imgSmall: 'This file only has a small image from the camera.',
    searchPart: 'The search stopped before it had looked into every folder. Open a subfolder to search only there.',
    loadFailed: 'The current content could not be loaded. Reload the page to try again.',
    patternInvalid: 'This search pattern is not valid or too long.',
    dlBusy: 'Too many downloads at the same time. Try again when one of them is finished.',
    dlTooLarge: 'The selection is too large for one download. Select fewer files or folders.',
    dlFailed: 'The download could not be started.',
    folderGone: 'This folder is no longer available.',
    fileFailed: 'This file could not be loaded.',
    txtPart: 'Only the beginning of this file is shown. Download it to read all of it.',
    readmePart: 'Only the beginning is shown. Open the file to read more.',

    arUnpacked: 'Unpacked size',
    arPassword: 'password',
    arTooMany: 'Too many files and folders to list them here.',
    arIncomplete: 'The list is incomplete: the archive is damaged, or it takes too long to read it.',
    arVolume: 'This is one part of a larger archive, only the files in it are listed.',
    arErrFormat: 'This archive can\'t be read.',
    arErrEncrypted: 'The names of the files are encrypted, the list needs the password.'
};
const blockTpl =
        `<div class="block">
            <h1 class="l10n-language">Language</h1>
            <div class="select">
                <select id="langs" name="langs" class="l10n_al-language"/>
            </div>
        </div>`;
const optionTpl = '<option/>';
const storekey = 'ext/l10n';
const loaded = {
    en: Object.assign({}, defaultTranslations)
};
let currentLang = loaded.en;


// Translates the elements below $root: a class like "l10n-name" stands for
// the text, "l10n_ph-name" for the placeholder, "l10n_al-name" for the name
// screen readers use, and "l10n_alt-name" for that of an image. One query finds them all, a
// large folder has more than 100,000 elements.
const attributes = {ph: 'placeholder', al: 'aria-label', alt: 'alt'};
const translate = $root => {
    $root.find('[class*="l10n"]').each(el => {
        each(dom(el).cls(), cls => {
            const [, attribute, key] = (/^l10n(?:_(ph|al|alt))?-(.+)$/).exec(cls) || [];
            const value = currentLang[key];
            if (value !== undefined && attribute) {
                el.setAttribute(attributes[attribute], value);
            } else if (value !== undefined) {
                el.textContent = value;
            }
        });
    });
};

// The fonts for Chinese, Japanese, and Korean (fonts.less): the ones for the
// language of the page, or else for the first such language of the browser.
const cjkFonts = [[/^zh-(hant|tw|hk|mo)\b/, 'tc'], [/^zh\b/, 'sc'], [/^ja\b/, 'jp'], [/^ko\b/, 'kr']];
const findCjkFonts = languages => {
    for (const language of languages) {
        const [, fonts] = cjkFonts.find(([re]) => re.test(language.toLowerCase())) || [];
        if (fonts) {
            return fonts;
        }
    }
    return null;
};

const setFonts = () => {
    const fonts = findCjkFonts([currentLang.isoCode, ...win.navigator.languages || []]);
    if (fonts) {
        win.document.documentElement.setAttribute('data-cjk', fonts);
    } else {
        win.document.documentElement.removeAttribute('data-cjk');
    }
};

const update = lang => {
    if (lang) {
        currentLang = lang;
    }

    win.document.documentElement.lang = currentLang.isoCode;
    setFonts();

    const sel = 'selected';
    dom('#langs option').rmAttr(sel).rmProp(sel);
    dom('#langs .' + currentLang.isoCode).attr(sel, '').prop(sel, true);

    translate(dom(win.document));
    format.setDefaultDateFormat(currentLang.dateFormat);

    dom('#items .item').each(el => {
        dom(el).find('.date').text(format.formatDate(el._item.time));
    });
};

// Resolves to null without an answer.
const loadLanguage = isoCode => {
    if (loaded[isoCode]) {
        return Promise.resolve(loaded[isoCode]);
    }

    return server.request({action: 'get', l10n: [isoCode]}).then(response => {
        // an error of the API is an answer: the option can be off
        if (!response || !response.l10n && !isStr(response.err)) {
            return null;
        }
        loaded[isoCode] = Object.assign({},
            defaultTranslations,
            response.l10n && response.l10n[isoCode],
            {isoCode}
        );
        return loaded[isoCode];
    });
};

let wanted = null; // the code of the language, also while it is loading
let retryTimer = null;

// Until the texts are there, the page keeps the ones it has.
const showLanguage = (isoCode, retryDelay = 1000) => {
    wanted = isoCode;
    win.clearTimeout(retryTimer);
    loadLanguage(isoCode).then(lang => {
        if (wanted !== isoCode) {
            return; // another one was chosen meanwhile
        }
        update(lang);
        if (!lang) {
            win.clearTimeout(retryTimer);
            retryTimer = win.setTimeout(() => showLanguage(isoCode, Math.min(retryDelay * 2, 30000)), retryDelay);
        }
    });
};

// Languages of browsers whose translation has another name. The script decides
// about Chinese, and the region if there is none.
const otherNames = [
    [/^zh-(hant|tw|hk|mo)\b/, 'zh-tw'],
    [/^zh\b/, 'zh-cn'],
    [/^pt(-br)?$/, 'pt-br'],
    [/^pt-/, 'pt-pt'],
    [/^(no|nn)\b/, 'nb']
];

// The translation for the language of the browser: the same one, the one with
// another name, or the one without the region.
const findLanguage = (languages, language) => {
    const lang = (language || '').toLowerCase();
    const [, otherName] = otherNames.find(([re]) => re.test(lang)) || [];
    return [lang, otherName, lang.split('-')[0]].find(isoCode => isoCode && languages[isoCode]);
};

const localize = (languages, isoCode, useBrowserLang) => {
    const storedIsoCode = store.get(storekey);

    if (languages[storedIsoCode]) {
        isoCode = storedIsoCode;
    } else if (useBrowserLang) {
        isoCode = findLanguage(languages, win.navigator.language) || isoCode;
    }

    if (!languages[isoCode]) {
        isoCode = 'en';
    }

    showLanguage(isoCode);
};

const initLangSelector = languages => {
    const $block = dom(blockTpl);
    const $select = $block.find('select')
        .on('change', ev => {
            const isoCode = ev.target.value;
            store.put(storekey, isoCode);
            localize(languages, isoCode, false);
        });

    each(languages, (language, isoCode) => {
        dom(optionTpl)
            .attr('value', isoCode)
            .addCls(isoCode)
            .text(isoCode + ' - ' + (isStr(language) ? language : language.lang))
            .appTo($select);
    });

    $block.appTo('#sidebar');
};

const init = () => {
    if (settings.enabled) {
        initLangSelector(langs);
    }

    event.sub('view.changed', () => {
        localize(langs, settings.lang, settings.useBrowserLang);
    });
    // content added later (e.g. previews) asks to be translated
    event.sub('l10n.refresh', translate);
};


init();
