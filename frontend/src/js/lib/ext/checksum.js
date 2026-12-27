import util from '../util/index.js';
import event from '../core/event.js';
import format from '../core/format.js';
import allsettings from '../core/settings.js';
import server from '../server.js';
import checksumList from './checksum-list.js';
const {dom, asButton} = util;


const win = global.window;
const settings = Object.assign({
    enabled: false
}, allsettings.checksum);
const tpl =
        `<div class="checksum">
            <div class="sum-title">SHA-256</div>
            <div class="sum-status" role="status"></div>
            <div class="sum-progress" aria-hidden="true"></div>
            <div class="sum-bar"><div></div></div>
            <code class="sum-value"></code>
            <p class="sum-match" role="status"></p>
            <div class="sum-copy el-button"></div>
            <div class="sum-check">
                <p class="l10n-sumCheck"></p>
                <code class="sum-command"></code>
            </div>
            <p class="sum-note l10n-sumNote"></p>
        </div>`;
const errors = {
    ERR_BUSY: 'sumBusy',
    ERR_FILE_CHANGED: 'sumChanged'
};
// how often to ask a server that is busy
const maxRetries = 10;

// what a list in the same folder says about the sum
const matchTpl = '<span class="sum-mark" aria-hidden="true"></span> <span></span> <a target="_blank"></a>';

const hasControl = name => [...name].some(char => char < ' ' || char === '\x7f');

// The command that prints the checksum of the download on the system of the
// visitor. The name comes from the server and ends up in a shell: it is quoted,
// or left out if that is not safe.
const commandFor = name => {
    const agent = win.navigator.userAgent;
    if ((/Android|iPhone|iPad|Mobile/).test(agent)) {
        return '';
    }
    if ((/Windows/).test(agent)) {
        return `certutil -hashfile "${name.startsWith('-') ? '.\\' : ''}${(/["%!^&|<>$\x60]/).test(name) || hasControl(name) ? 'FILE' : name}" SHA256`;
    }
    const file = hasControl(name) ? 'FILE' : `'${(name.startsWith('-') ? './' : '') + name.replace(/'/g, '\'\\\'\'')}'`;
    return ((/Mac OS X/).test(agent) ? 'shasum -a 256 ' : 'sha256sum ') + file;
};

const select = el => {
    const range = win.document.createRange();
    range.selectNodeContents(el);
    const selection = win.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
};

// The clipboard interface only exists with HTTPS. The old command works without
// it, and if it does not, the text is selected.
const copy = async el => {
    try {
        await win.navigator.clipboard.writeText(el.textContent);
        return true;
    } catch {
        select(el);
        return win.document.execCommand('copy');
    }
};

// Shows the checksum of an item in a new element, and how far the server is.
// The server stops when nobody asks any more: stop() ends that.
const create = (item, onChange = () => {}) => {
    const $el = dom(tpl);
    const $status = $el.find('.sum-status');
    const $bar = $el.find('.sum-bar');
    const $progress = $el.find('.sum-progress').hide();
    const $value = $el.find('.sum-value').hide();
    const $copy = asButton($el.find('.sum-copy'));
    const $match = $el.find('.sum-match').hide();
    const $check = $el.find('.sum-check').hide();
    const $note = $el.find('.sum-note').hide();
    let isWanted = true;
    // the lists are small and there before the sum
    const loading = checksumList.load(item).catch(() => () => null);

    const translate = () => {
        event.pub('l10n.refresh', $el);
        onChange();
    };
    const setText = ($target, cls, key) => $target.attr('class', `${cls} l10n-${key}`);

    const fail = key => {
        $bar.hide();
        $progress.hide();
        $status.show();
        setText($status, 'sum-status sum-error', key);
        translate();
    };

    const showMatch = ({list, isSame}) => {
        $match[0].innerHTML = matchTpl;
        const [mark, text, link] = $match[0].children;
        mark.textContent = isSame ? '\u2713' : '\u2717';
        text.className = isSame ? 'l10n-sumSame' : 'l10n-sumOther';
        link.textContent = list.label;
        link.href = list.absHref;
        $match.addCls(isSame ? 'sum-same' : 'sum-other').show();
        translate();
    };

    const finish = sum => {
        $bar.hide();
        $progress.hide();
        $status.hide();
        $value.text(sum).show();
        $copy.show();
        const command = commandFor(item.label);
        if (command) {
            $check.show().find('.sum-command').text(command);
        }
        $note.show();
        translate();
        loading.then(compare => {
            const found = compare(sum);
            if (found && isWanted) {
                showMatch(found);
            }
        });
    };

    const ask = () => {
        const data = {action: 'get', checksum: item.absHref};
        server.requestPatiently(data, () => isWanted, maxRetries).then(json => {
            if (!isWanted) {
                return;
            }
            const state = json && json.checksum;
            if (!state) {
                fail(errors[json && json.err] || 'sumFailed');
            } else if (state.sum) {
                finish(state.sum);
            } else {
                const part = state.size ? state.done / state.size : 0;
                $bar.children().css({width: part * 100 + '%'});
                $status.hide();
                $progress.show()
                    .text(`${Math.floor(part * 100)} % (${format.formatSize(state.done)} / ${format.formatSize(state.size)})`);
                ask();
            }
        });
    };

    setText($status, 'sum-status', 'sumWorking');
    setText($copy, 'sum-copy el-button', 'sumCopy');
    $copy.hide().on('click', () => {
        copy($value[0]).then(isCopied => {
            if (isCopied) {
                setText($copy, 'sum-copy el-button', 'sumCopied');
                translate();
            }
        });
    });
    translate();
    ask();
    return {
        $el,
        stop: () => {
            isWanted = false;
        }
    };
};


export default {
    isEnabled: settings.enabled,
    create
};
