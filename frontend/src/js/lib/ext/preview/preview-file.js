import util from '../../util/index.js';
import config from '../../config.js';
import event from '../../core/event.js';
import format from '../../core/format.js';
import settings from '../../core/settings.js';
import panel from './panel.js';
import preview from './preview.js';
const {dom, isNum, keys} = util;


// The page for files without a preview: what is known about the file, and the
// bar with its download and checksum. It has to be imported after the others.

const tpl =
        `<div id="pv-content-pkg" class="plain" tabindex="-1">
            <div class="pkg-head">
                <img class="pkg-icon" alt=""/>
                <div class="pkg-title"><div class="pkg-name"></div></div>
            </div>
            <dl class="pkg-fields"></dl>
            <div class="pkg-foot">
                <span class="l10n-previewNone"></span>
                <a class="l10n-download"></a>
            </div>
        </div>`;
// these have no list of types in the options
const fixedTypes = {
    'preview-html': ['txt-html'],
    'preview-pdf': ['x-pdf'],
    'preview-ar': ['ar-7z', 'ar-rar', 'ar-zip'],
    'preview-pkg': ['ar-apk', 'ar-deb', 'ar-ipk', 'ar-pkg', 'ar-rpm']
};
const names = ['preview-aud', 'preview-img', 'preview-txt', 'preview-vid', ...keys(fixedTypes)];

// A preview that is switched off: a click opens or downloads the file.
const switchedOff = () => names
    .filter(name => !settings[name]?.enabled)
    .flatMap(name => fixedTypes[name] || settings[name]?.types || keys(settings[name]?.styles || {}));

const getTypes = () => {
    const others = new Set([...preview.getTypes(), ...switchedOff()]);
    return [...keys(config.types), 'file'].filter(type => !others.has(type) && !type.startsWith('folder'));
};

const addField = ($el, key, value) => {
    dom('<dt></dt>').addCls('l10n-' + key).appTo($el);
    dom('<dd></dd>').text(value).appTo($el);
};

const load = item => {
    const $el = dom(tpl);
    $el.find('.pkg-icon').attr('src', item.icon);
    $el.find('.pkg-name').text(item.label);
    const $fields = $el.find('.pkg-fields');
    if (isNum(item.size)) {
        addField($fields, 'size', format.formatSize(item.size));
    }
    if (isNum(item.time)) {
        addField($fields, 'lastModified', format.formatDate(item.time));
    }
    $el.find('a').attr('href', item.absHref).attr('download', item.label);
    event.pub('l10n.refresh', $el);
    return Promise.resolve($el);
};

if (settings.preview?.enabled !== false && settings['preview-file']?.enabled) {
    // the browser may be able to show a file of an unknown type
    preview.register(getTypes(), load, panel.adjust, {isDownload: item => item.type !== 'file', passModifiers: true});
}
