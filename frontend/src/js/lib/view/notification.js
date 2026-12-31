import util from '../util/index.js';
import event from '../core/event.js';
import base from './base.js';
const {dom} = util;


const win = global.window;
const messageTime = 10000;

const init = () => {
    const $el = dom('<div id="notification" role="status"></div>').hide().appTo(base.$root);

    let timer = null;

    const set = content => {
        win.clearTimeout(timer);
        $el.rmCls('message');
        if (content) {
            $el.html(content).show();
        } else {
            $el.hide();
        }
    };

    // Tells something for some seconds, or until it is clicked.
    const tell = l10nKey => {
        set(`<p class="l10n-${l10nKey}"></p>`);
        $el.addCls('message');
        event.pub('l10n.refresh', $el);
        timer = win.setTimeout(set, messageTime);
    };

    $el.on('click', () => $el.hasCls('message') && set());

    return {
        $el,
        set,
        tell
    };
};

export default init();
