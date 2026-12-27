import util from '../../util/index.js';
import server from '../../server.js';
import event from '../../core/event.js';
import allsettings from '../../core/settings.js';
import preview from './preview.js';
const {dom, includes} = util;
const win = global.window;


const settings = Object.assign({
    enabled: false,
    photoInfo: true,
    size: null,
    types: []
}, allsettings['preview-img']);
const tpl = '<img id="pv-content-img"/>';
const smallTpl = '<li role="none" class="bar-left bar-label"><span class="l10n-imgSmall"></span></li>';

// Browsers can't show RAW photos. The server sends the JPEG image that the
// camera stored in the file (raw.go), some old ones only stored a small one.
const rawType = 'img-raw';
const smallRaw = 800;

const updateGui = () => {
    const el = dom('#pv-content-img')[0];
    if (!el) {
        return;
    }

    const elW = el.offsetWidth;

    const labels = [preview.item.label];
    const isRaw = preview.item.type === rawType;
    const elNW = el.naturalWidth;
    const elNH = el.naturalHeight;
    if (isRaw) {
        labels.push(`JPEG ${elNW}x${elNH}`);
    } else if (!dom(el).hasCls('sample')) {
        labels.push(String(elNW) + 'x' + String(elNH));
        labels.push(String((100 * elW / elNW).toFixed(0)) + '%');
    }
    preview.setLabels(labels);
    if (isRaw && Math.max(elNW, elNH) < smallRaw) {
        const $small = dom(smallTpl);
        $small.appTo('#pv-buttons');
        event.pub('l10n.refresh', $small);
    }
};

// how often to ask a server that is busy (33 seconds)
const maxRetries = 15;

// The server can make a JPEG of these types (magickImages in thumb.go), for
// browsers that don't know them or can't show a certain file, like an AVIF
// image with 12 bits. It allows this width for them (fallbackSample).
const convertedTypes = ['img-avif', 'img-heic', 'img-ico', 'img-jp2', 'img-jxl', 'img-tga', 'img-tiff', 'x-psd'];
const fallbackSize = 1920;

const requestSample = (item, size) => {
    const query = {
        action: 'get',
        thumbs: [{
            type: 'img',
            href: item.absHref,
            width: size,
            height: 0
        }]
    };
    return server.requestPatiently(query, () => preview.item === item, maxRetries).then(json => {
        return json && json.thumbs && json.thumbs[0] ? json.thumbs[0] : null;
    });
};

// Some images have a size, but the browser can't decode them. There is no
// error then, it just draws nothing.
const isBlank = el => {
    const canvas = win.document.createElement('canvas');
    canvas.width = 16;
    canvas.height = 16;
    try {
        const context = canvas.getContext('2d');
        context.drawImage(el, 0, 0, 16, 16);
        return context.getImageData(0, 0, 16, 16).data.every((value, idx) => idx % 4 !== 3 || value === 0);
    } catch {
        return false; // e.g. a proxy sends the file from another server
    }
};

// Resolves to the image, or to null if the browser can't show it.
const loadImage = (href, isChecked) => new Promise(resolve => {
    const $el = dom(tpl);
    const el = $el[0];
    let timer = null;
    const done = content => {
        win.clearInterval(timer);
        resolve(content);
    };
    if (!isChecked) {
        // show the image as soon as its size is known, the browser draws
        // the rest while it loads (large or progressive images)
        timer = win.setInterval(() => {
            if (el.naturalWidth > 0) {
                done($el);
            }
        }, 50);
    }
    $el.on('load', () => done(isChecked && isBlank(el) ? null : $el))
        .on('error', () => done(null))
        .attr('src', href);
});

const load = item => {
    const isRaw = item.type === rawType;
    const isConverted = includes(convertedTypes, item.type);
    const isWanted = () => preview.item === item;
    const original = () => isWanted() ? loadImage(item.absHref, isConverted) : null;
    const sample = size => isWanted() ? requestSample(item, size).then(href => {
        return href && isWanted() ? loadImage(href).then($el => $el && $el.addCls('sample')) : null;
    }) : null;

    // without a sample (e.g. too large to scale) show the original
    return Promise.resolve(settings.size ? sample(settings.size) : null)
        .then($el => $el || isRaw ? $el : original()) // don't load a RAW file for nothing
        .then($el => $el || !(isConverted || isRaw) || settings.size ? $el : sample(fallbackSize))
        .then($el => $el ? $el.attr('alt', item.label) : preview.unsupported(item));
};

const init = () => {
    if (settings.enabled) {
        preview.register(settings.types, load, updateGui, {hasPhoto: settings.photoInfo});
    }
};

init();
