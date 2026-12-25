import util from '../../util/index.js';
import settings from '../../core/settings.js';
const {withVersion} = util;


const win = global.window;
// for one text, 200 KB of usual code take 0.2 seconds
const maxTime = 3000;
let worker = null;
let jobs = {};
let lastId = 0;


// The texts that are waiting stay without colors. The next one gets a new worker.
const stop = () => {
    Object.values(jobs).forEach(job => win.clearTimeout(job.timer));
    jobs = {};
    worker.terminate();
    worker = null;
};

const onMessage = ({data: {id, isStarted, html}}) => {
    const job = jobs[id];
    if (isStarted) {
        // not before: the first text waits until the script is loaded
        job.timer = win.setTimeout(stop, maxTime);
        return;
    }
    win.clearTimeout(job.timer);
    delete jobs[id];
    if (html) {
        job.el.innerHTML = html;
    }
};

// Colors the text of an element later. The source is the name of a file (label)
// or of a language. If that fails, the text just stays as it is.
const highlight = (el, source) => {
    if (!worker) {
        worker = new win.Worker(withVersion(settings.publicHref + 'js/highlight.js', settings.assetVersion));
        worker.onmessage = onMessage;
        worker.onerror = stop;
    }
    lastId += 1;
    jobs[lastId] = {el};
    worker.postMessage({...source, id: lastId, text: el.textContent});
};


export default highlight;
