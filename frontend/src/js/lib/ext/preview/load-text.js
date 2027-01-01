const win = global.window;


// The beginning of a text up to its last whole line. Without one, only a
// character that was cut in two is removed.
const cut = text => {
    const end = text.lastIndexOf('\n') + 1;
    return end ? text.slice(0, end) : text.replace(/\ufffd+$/, '');
};

// Loads the text of a file, or only the beginning if it is larger than maxSize.
const loadText = (item, maxSize) => {
    const XHR = win.XMLHttpRequest;

    return new Promise((resolve, reject) => {
        const xhr = new XHR();
        // the text of any other answer is not that of the file
        const isFile = () => xhr.status === 200 || xhr.status === 206;
        const callback = () => {
            if (xhr.readyState !== XHR.DONE) {
                return;
            }
            try {
                const [, total] = (/\/(\d+)$/).exec(xhr.status === 206 && xhr.getResponseHeader('Content-Range')) || [];
                const isPart = total > maxSize;
                const isEmpty = xhr.status === 416; // the file has no such range any more
                const content = isEmpty ? '' : xhr.responseText || '';
                resolve({content: isPart ? cut(content) : content, isPart, isFailed: !isEmpty && !isFile()});
            } catch (err) {
                reject(String(err));
            }
        };

        xhr.open('GET', item.absHref, true);
        xhr.onreadystatechange = callback;
        if (maxSize > 0 && !(item.size <= maxSize)) {
            xhr.setRequestHeader('Range', `bytes=0-${maxSize - 1}`);
            // some proxies ignore the range and send the whole file
            xhr.onprogress = ev => {
                if (ev.loaded > maxSize && isFile()) {
                    resolve({content: cut(xhr.responseText.slice(0, maxSize)), isPart: true});
                    xhr.abort();
                }
            };
        }
        xhr.send();
    });
};


export default loadText;
