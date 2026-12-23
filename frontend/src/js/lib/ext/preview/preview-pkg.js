import util from '../../util/index.js';
import event from '../../core/event.js';
import format from '../../core/format.js';
import settings from '../../core/settings.js';
import server from '../../server.js';
import preview from './preview.js';
const {dom, each} = util;


const formats = {
    rpm: 'RPM',
    deb: 'DEB',
    apk: 'Alpine' // Android apps are named .apk too
};
const errors = {
    ERR_PKG_ANDROID: 'pkgErrAndroid',
    ERR_PKG_VERSION: 'pkgErrVersion'
};
// longer lists start closed
const maxOpenItems = 12;
// the server reads only a few packages at a time
const retryDelay = 300;
const maxRetries = 10;
const tpl =
        `<div id="pv-content-pkg" tabindex="-1">
            <div class="pkg-head">
                <img class="pkg-icon" alt=""/>
                <div class="pkg-title">
                    <div class="pkg-name"></div>
                    <div class="pkg-version"></div>
                </div>
                <div class="pkg-badges"></div>
            </div>
            <p class="pkg-summary"></p>
            <dl class="pkg-fields"></dl>
            <div class="pkg-description"></div>
            <div class="pkg-relations"></div>
            <div class="pkg-foot">
                <span class="l10n-pkgNote"></span>
                <a class="pkg-download l10n-download"></a>
            </div>
        </div>`;
const relationTpl =
        `<details>
            <summary><span class="pkg-rel"></span> <span class="pkg-count"></span></summary>
            <ul></ul>
        </details>`;

// Everything in a package is untrusted: it is only ever set as text, and
// only web addresses become links.
const isWebHref = href => (/^https?:\/\//i).test(href);

const addField = ($fields, name, value) => {
    if (!value) {
        return;
    }
    const $value = dom('<dd></dd>');
    if (name === 'Homepage' && isWebHref(value)) {
        dom('<a target="_blank" rel="noopener noreferrer"></a>').attr('href', value).text(value).appTo($value);
    } else {
        $value.text(value);
    }
    $fields.app(dom('<dt></dt>').addCls('l10n-pkg' + name)).app($value);
};

const addRelation = ($relations, {name, items, total}) => {
    const $details = dom(relationTpl);
    $details.find('.pkg-rel').addCls('l10n-pkg' + name);
    $details.find('.pkg-count').text(total > items.length ? `${items.length} / ${total}` : total);
    each(items, item => dom('<li></li>').text(item).appTo($details.find('ul')));
    $details[0].open = items.length <= maxOpenItems;
    $details.appTo($relations);
};

const render = (item, info) => {
    const $el = dom(tpl);
    $el.find('.pkg-icon').attr('src', item.icon);
    $el.find('.pkg-name').text(info.name);
    $el.find('.pkg-version').text(info.version);
    each([formats[info.format], info.arch], label => {
        if (label) {
            dom('<span></span>').text(label).appTo($el.find('.pkg-badges'));
        }
    });
    $el.find('.pkg-summary').text(info.summary || '');
    if (info.description !== info.summary) {
        $el.find('.pkg-description').text(info.description || '');
    }

    const $fields = $el.find('.pkg-fields');
    addField($fields, 'License', info.license);
    addField($fields, 'Homepage', info.url);
    addField($fields, 'Maintainer', info.maintainer);
    addField($fields, 'Vendor', info.vendor);
    addField($fields, 'Section', info.section);
    addField($fields, 'Priority', info.priority);
    addField($fields, 'Source', info.source);
    addField($fields, 'Built', info.built && format.formatDate(info.built * 1000));
    addField($fields, 'Size', format.formatSize(item.size));
    addField($fields, 'InstalledSize', info.installedSize && format.formatSize(info.installedSize));
    addField($fields, 'Compression', info.compression);
    each(info.relations || [], relation => addRelation($el.find('.pkg-relations'), relation));

    $el.find('.pkg-download').attr('href', item.absHref).attr('download', item.label);
    event.pub('l10n.refresh', $el);
    return $el;
};

const request = (item, retries = maxRetries) => {
    return server.request({action: 'get', pkg: item.absHref}).then(json => {
        if (json.err !== 'ERR_BUSY' || !retries) {
            return json;
        }
        return new Promise(resolve => global.window.setTimeout(resolve, retryDelay))
            .then(() => preview.item === item ? request(item, retries - 1) : json);
    });
};

const load = item => {
    return request(item).then(json => {
        return json.pkg ? render(item, json.pkg) : preview.unsupported(item, errors[json.err] || 'pkgErrFormat');
    });
};

const adjust = () => {
    if (preview.item) {
        preview.setLabels([preview.item.label, format.formatSize(preview.item.size)]);
    }
    // The panel is centered now. When a list is opened it only grows down to
    // the end of the container: the line that was clicked stays in its place.
    const el = dom('#pv-content-pkg')[0];
    if (el) {
        el.style.maxHeight = el.parentNode.offsetHeight - el.offsetTop + 'px';
    }
};

if (settings.preview?.enabled !== false && settings['preview-pkg']?.enabled) {
    preview.register(['ar-apk', 'ar-deb', 'ar-rpm'], load, adjust);
}
