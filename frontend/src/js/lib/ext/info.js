import kjua from 'kjua';
import util from '../util/index.js';
import event from '../core/event.js';
import format from '../core/format.js';
import resource from '../core/resource.js';
import allsettings from '../core/settings.js';
import store from '../core/store.js';
const {isNum, dom, asButton} = util;



const settings = Object.assign({
    enabled: false,
    show: false,
    qrcode: true,
    qrColor: '#999'
}, allsettings.info);
const tpl =
        `<div id="info" class="l10n_al-info" role="complementary">
            <div class="icon"><img alt=""/></div>
            <div class="block">
                <div class="label"></div>
                <div class="time"></div>
                <div class="size"></div>
                <div class="content">
                    <span class="folders"></span> <span class="l10n-folders"></span>,
                    <span class="files"></span> <span class="l10n-files"></span>
                </div>
            </div>
            <div class="qrcode"/>
        </div>`;
const settingsTpl =
        `<div id="info-settings" class="block">
            <h1 class="l10n-info">Info</h1>
            <div id="view-info" class="button view">
                <img src="${resource.image('info-toggle')}" alt=""/>
            </div>
        </div>`;
const storekey = 'ext/info';
let $img;
let $label;
let $time;
let $size;
let $content;
let $folders;
let $files;
let $qrcode;
let currentFolder;
let shown;


const updateSettings = () => {
    if (store.get(storekey)) {
        dom('#view-info').addCls('active').attr('aria-pressed', true);
        dom('#info').show();
    } else {
        dom('#view-info').rmCls('active').attr('aria-pressed', false);
        dom('#info').hide();
    }
};

const updateDetails = item => {
    if (isNum(item.time)) {
        $time.text(format.formatDate(item.time));
    } else {
        $time.text('.');
    }

    if (isNum(item.size)) {
        $size.text(format.formatSize(item.size));
        $size.show();
    } else {
        $size.hide();
    }

    if (item.isContentFetched) {
        const stats = item.getStats();
        $folders.text(stats.folders);
        $files.text(stats.files);
        $content.show();
        $label.addCls('short'); // leaves room for this line
    } else {
        $content.hide();
        $label.rmCls('short');
    }
};

const update = item => {
    shown = item;
    let src = item.thumbRational || item.icon;
    const isThumb = !!item.thumbRational;

    if (item.isCurrentFolder() || !src) {
        src = resource.icon('folder');
    }

    $img.attr('src', src);
    if (isThumb) {
        $img.addCls('thumb');
    } else {
        $img.rmCls('thumb');
    }

    $label.text(item.label);
    updateDetails(item);

    if (settings.qrcode) {
        const loc = global.window.location;
        $qrcode.clr().app(kjua({
            render: 'image',
            size: 200,
            fill: settings.qrFill,
            back: settings.qrBack,
            text: loc.protocol + '//' + loc.host + item.absHref,
            // whole pixels per module would let the size change with the text
            crisp: false,
            quiet: 1
        })).find('img').attr('alt', 'QR code');
    }
};

const onMouseenter = item => {
    update(item);
};

const onMouseleave = () => {
    update(currentFolder);
};

const onLocationChanged = item => {
    currentFolder = item;
    update(currentFolder);
};

// The mouse does not leave a row that is taken away.
const isGone = item => !!item.parent && item.parent.content[item.absHref] !== item;

const onLocationRefreshed = () => {
    if (shown !== currentFolder && isGone(shown)) {
        update(currentFolder);
    } else {
        updateDetails(shown);
    }
};

const init = () => {
    if (!settings.enabled) {
        return;
    }

    const $info = dom(tpl).hide().appTo('#mainrow');
    $img = $info.find('.icon img');
    $label = $info.find('.label');
    $time = $info.find('.time');
    $size = $info.find('.size');
    $content = $info.find('.content');
    $folders = $info.find('.folders');
    $files = $info.find('.files');
    $qrcode = $info.find('.qrcode');

    if (!settings.qrcode) {
        $qrcode.rm();
    }

    asButton(dom(settingsTpl).appTo('#sidebar').find('#view-info'), 'info')
        .on('click', ev => {
            store.put(storekey, !store.get(storekey));
            updateSettings();
            event.pub('resize');
            ev.preventDefault();
        });

    // ensure stored value is boolean, otherwise set default
    if (typeof store.get(storekey) !== 'boolean') {
        store.put(storekey, settings.show);
    }
    updateSettings();

    event.sub('location.changed', onLocationChanged);
    event.sub('location.refreshed', onLocationRefreshed);
    event.sub('item.mouseenter', onMouseenter);
    event.sub('item.mouseleave', onMouseleave);
};


init();
