import util from './util/index.js';
const {each, dom} = util;

const XHR = global.window.XMLHttpRequest;

const request = data => {
    return new Promise(resolve => {
        const xhr = new XHR();
        const on_ready_state_change = () => {
            if (xhr.readyState === XHR.DONE) {
                try {
                    resolve(JSON.parse(xhr.responseText));
                } catch (err) {
                    resolve({err, txt: xhr.responseText});
                }
            }
        };

        xhr.open('POST', '?', true);
        xhr.onreadystatechange = on_ready_state_change;
        xhr.setRequestHeader('Content-Type', 'application/json;charset=utf-8');
        xhr.send(JSON.stringify(data));
    });
};

let frames = 0;

// The error in a frame, or null without one: the text of a page of the browser
// or of a proxy says nothing to the visitor.
const readError = frame => {
    try {
        return JSON.parse(frame.contentDocument.body.textContent).err || null;
    } catch {
        return null;
    }
};

// Downloads what the server sends for a form. In a hidden frame, because the
// browser shows an error instead of the page: only then the frame gets content,
// and onError is called. Nothing tells when a download has started, so
// the frame has to stay.
const formRequest = (data, onError) => {
    frames += 1;
    const name = 'download-' + frames;
    const $frame = dom('<iframe class="hidden" aria-hidden="true" tabindex="-1"></iframe>').attr('name', name).appTo('body');
    const $form = dom('<form method="post" action="?" style="display:none;"/>').attr('target', name);

    each(data, (val, key) => {
        dom('<input type="hidden"/>')
            .attr('name', key)
            .attr('value', val)
            .appTo($form);
    });

    let isSent = false;
    $frame.on('load', () => {
        // some browsers load the empty frame late
        const isEmpty = !isSent || $frame[0].contentDocument?.URL === 'about:blank';
        if (!isEmpty) {
            onError(readError($frame[0]));
            $frame.rm();
        }
    });
    $form.appTo('body');
    isSent = true;
    $form[0].submit();
    $form.rm();
};

const server = {request, formRequest};

// The server works on a few requests for thumbnails and packages of a client
// at a time and refuses the others (ERR_BUSY): ask again, less and less
// often, as long as the answer is wanted.
server.requestPatiently = (data, isWanted, retries = Infinity, delay = 300) => {
    return server.request(data).then(json => {
        if (!json || json.err !== 'ERR_BUSY' || !retries) {
            return json;
        }
        return new Promise(resolve => global.window.setTimeout(resolve, delay))
            .then(() => isWanted() ? server.requestPatiently(data, isWanted, retries - 1, Math.min(delay * 1.5, 3000)) : json);
    });
};

export default server;
