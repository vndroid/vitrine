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

const formRequest = data => {
    const $form = dom('<form method="post" action="?" style="display:none;"/>');

    each(data, (val, key) => {
        dom('<input type="hidden"/>')
            .attr('name', key)
            .attr('value', val)
            .appTo($form);
    });

    $form.appTo('body');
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
