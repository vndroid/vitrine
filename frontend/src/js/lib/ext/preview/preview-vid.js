import util from '../../util/index.js';
import allsettings from '../../core/settings.js';
import store from '../../core/store.js';
import preview from './preview.js';
import subtitles from './subtitles.js';
const {dom, isNum} = util;


const storekey = 'ext/preview-vid';
const settings = Object.assign({
    enabled: false,
    autoplay: true,
    muted: true,
    subtitles: true,
    types: []
}, allsettings['preview-vid']);
const tpl = '<video id="pv-content-vid"/>';

const updateGui = () => {
    const el = dom('#pv-content-vid')[0];
    if (!el) {
        return;
    }

    const elW = el.offsetWidth;
    const elVW = el.videoWidth;
    const elVH = el.videoHeight;

    preview.setLabels([
        preview.item.label,
        String(elVW) + 'x' + String(elVH),
        String((100 * elW / elVW).toFixed(0)) + '%'
    ]);
};

// The sound is the one that the visitor chose, or the default.
const setSound = el => {
    let {isMuted, volume} = store.get(storekey) || {isMuted: settings.muted, volume: 1};
    volume = isNum(volume) && volume >= 0 && volume <= 1 ? volume : 1;
    el.muted = !!isMuted;
    el.volume = volume;
    el.addEventListener('volumechange', () => {
        // also comes for the changes above, and phones ignore the volume
        if (el.muted === !!isMuted && Math.abs(el.volume - volume) < 0.001) {
            return;
        }
        ({muted: isMuted, volume} = el);
        store.put(storekey, {isMuted, volume});
    });
};

const addUnloadFn = el => {
    el.unload = () => {
        el.pause();
        el.src = '';
        el.load();
    };
};

const load = item => {
    return new Promise(resolve => {
        let failed = false;
        const $el = dom(tpl)
            .on('loadedmetadata', () => resolve($el))
            // unsupported format or broken file: offer the download instead
            // of a spinner that never ends
            .on('error', () => {
                if (!failed) {
                    failed = true;
                    resolve(preview.unsupported(item));
                }
            })
            .attr('controls', 'controls');
        if (settings.autoplay) {
            $el.attr('autoplay', 'autoplay');
            $el.on('loadeddata', () => {
                const isPlaying = $el[0].currentTime > 0 && !$el[0].paused && !$el[0].ended;
                if (!isPlaying) {
                    $el[0].play();
                }
            });
        }
        setSound($el[0]);
        addUnloadFn($el[0]);
        if (settings.subtitles) {
            subtitles.add(item, $el[0], () => preview.item === item).catch(() => {/* the video plays without them */});
        }
        $el.attr('src', item.absHref);
    });
};

const init = () => {
    if (settings.enabled) {
        preview.register(settings.types, load, updateGui);
    }
};

init();
