import util from '../../util/index.js';
import preview from './preview.js';
const {dom} = util;


const play = el => {
    const isPlaying = el.currentTime > 0 && !el.paused && !el.ended;
    if (!isPlaying) {
        // the browser can refuse it
        Promise.resolve(el.play()).catch(() => {/* the visitor can start it */});
    }
};

// Loads a file into a new audio or video element. Resolves to it, or to a
// message if the browser can't play the file. When the visitor leaves, before or
// after that, the player stops: without its preview it can still make sounds.
const loadPlayer = (tpl, item, {autoplay, onLeave, prepare}) => {
    return new Promise(resolve => {
        let isOpen = true;
        const $el = dom(tpl).attr('controls', 'controls');
        const el = $el[0];

        onLeave(() => {
            isOpen = false;
            el.pause();
            el.removeAttribute('src');
            el.load(); // ends the download
        });
        $el
            .on('loadedmetadata', () => isOpen && resolve($el))
            // unsupported format or broken file: offer the download instead
            // of a spinner that never ends
            .on('error', () => {
                if (isOpen) {
                    resolve(preview.unsupported(item));
                }
            });
        if (autoplay) {
            $el.attr('autoplay', 'autoplay').on('loadeddata', () => isOpen && play(el));
        }
        if (prepare) {
            prepare(el);
        }
        $el.attr('src', item.absHref);
    });
};


export default loadPlayer;
