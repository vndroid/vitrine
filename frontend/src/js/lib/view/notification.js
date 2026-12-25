import util from '../util/index.js';
import base from './base.js';
const {dom} = util;


const init = () => {
    const $el = dom('<div id="notification" role="status"></div>').hide().appTo(base.$root);

    const set = content => {
        if (content) {
            $el.html(content).show();
        } else {
            $el.hide();
        }
    };

    return {
        set
    };
};

export default init();
