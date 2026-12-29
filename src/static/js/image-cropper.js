const ImageCropper = {
    aspectRatio: 16 / 9,
    outputWidth: 800,
    outputHeight: 450,
    zoomStep: 0.1,

    init() {
        this.section = document.getElementById('image-preview-section');
        this.source = document.getElementById('crop-image');
        this.preview = document.getElementById('preview-result');
        this.output = document.getElementById('cropped-image-data');

        this.source.addEventListener('load', () => this.build());
        this.initInputs();

        document.getElementById('reset-crop').addEventListener('click', () => this.build());
        document.getElementById('zoom-in').addEventListener('click', () => this.zoom(this.zoomStep));
        document.getElementById('zoom-out').addEventListener('click', () => this.zoom(-this.zoomStep));
        this.output.form.addEventListener('submit', () => this.updateOutput());

        new ResizeObserver(() => {
            if (this.cropper && this.source.parentElement.clientWidth !== this.builtWidth) {
                this.build();
            }
        }).observe(this.source.parentElement);

        const isRejectedForm = this.output.value !== '';
        if (isRejectedForm) {
            this.open(this.output.value);
        }
    },

    initInputs() {
        const input = document.getElementById('image');
        const currentImage = document.getElementById('current-image');

        input.addEventListener('change', () => {
            const file = input.files[0];
            if (!file) {
                this.close();
                return;
            }
            const reader = new FileReader();
            reader.onload = () => this.open(reader.result);
            reader.readAsDataURL(file);
        });

        document.getElementById('change-image-btn')?.addEventListener('click', () => {
            input.style.display = 'block';
            document.getElementById('upload-help').style.display = 'block';
            input.click();
        });
        document.getElementById('crop-existing-btn')?.addEventListener('click', () => this.open(currentImage.src));
    },

    open(url) {
        this.section.classList.add('has-image');
        const currentImageContainer = document.getElementById('current-image-container');
        if (currentImageContainer) {
            currentImageContainer.style.display = 'none';
            const removeImage = document.getElementById('remove-image');
            if (removeImage) {
                removeImage.checked = false;
            }
        }
        this.source.src = url;
        this.preview.src = url;
    },

    close() {
        this.section.classList.remove('has-image');
        this.destroy();
        this.output.value = '';
    },

    destroy() {
        this.cropper?.destroy();
        this.cropper = null;
    },

    // The canvas has the same aspect ratio as the image, so the image fills it completely.
    // Together with limitSelection() and the limits in zoom(), this keeps the selection inside
    // the image. "precise" prevents rounding, which could make the selection exceed the canvas.
    build() {
        this.destroy();
        const { naturalWidth, naturalHeight } = this.source;
        this.builtWidth = this.source.parentElement.clientWidth;
        this.cropper = new Cropper.Cropper(this.source, {
            template: `
                <cropper-canvas background style="width: 100%; min-width: 0; min-height: 0; aspect-ratio: ${naturalWidth} / ${naturalHeight}">
                    <cropper-image translatable></cropper-image>
                    <cropper-shade hidden></cropper-shade>
                    <cropper-handle action="select" plain></cropper-handle>
                    <cropper-selection aspect-ratio="${this.aspectRatio}" initial-coverage="1" precise movable resizable>
                        <cropper-grid role="grid" bordered covered></cropper-grid>
                        <cropper-crosshair centered></cropper-crosshair>
                        <cropper-handle action="move" plain></cropper-handle>
                        ${['n', 'e', 's', 'w', 'ne', 'nw', 'se', 'sw'].map(side => `<cropper-handle action="${side}-resize"></cropper-handle>`).join('')}
                    </cropper-selection>
                </cropper-canvas>`,
        });

        this.cropper.getCropperSelection().addEventListener('change', event => {
            this.limitSelection(event);
            this.scheduleOutput();
        });
        this.cropper.getCropperCanvas().addEventListener('action', ({ detail }) => {
            if (detail.scale) {
                this.zoom(detail.scale, detail.centerX ?? detail.relatedEvent.pageX, detail.centerY ?? detail.relatedEvent.pageY);
            }
        });
    },

    // Cropper's min-inset rejects changes that go too far, so fast movements would stop before the edge.
    limitSelection(event) {
        const selection = event.target;
        const next = event.detail;
        const canvasRect = this.cropper.getCropperCanvas().getBoundingClientRect();
        const tolerance = 0.001;
        const overflow = Math.max(
            -next.x,
            -next.y,
            next.x + next.width - canvasRect.width,
            next.y + next.height - canvasRect.height,
        );
        if (overflow <= tolerance) return;

        event.preventDefault();
        const { x, y, width, height } = selection;
        if (Math.abs(next.width - width) <= tolerance) {
            const limitedX = Math.min(Math.max(next.x, 0), canvasRect.width - width);
            const limitedY = Math.min(Math.max(next.y, 0), canvasRect.height - height);
            selection.$change(limitedX, limitedY);
            // Otherwise, parts of a zoomed image could not be reached.
            this.panImage(limitedX - next.x, limitedY - next.y);
            return;
        }

        // Resizes as far as possible while keeping the aspect ratio.
        const share = (from, to, limit) => (to < 0 ? from / (from - to) : to > limit ? (limit - from) / (to - from) : 1);
        const part = Math.max(0, Math.min(
            share(x, next.x, canvasRect.width),
            share(y, next.y, canvasRect.height),
            share(x + width, next.x + next.width, canvasRect.width),
            share(y + height, next.y + next.height, canvasRect.height),
        ));
        const between = (from, to) => from + (to - from) * part;
        selection.$change(between(x, next.x), between(y, next.y), between(width, next.width), between(height, next.height));
    },

    // Cropper's own zoom lets the image become smaller than the selection.
    zoom(ratio, pageX, pageY) {
        if (!this.cropper) return;

        const canvasRect = this.cropper.getCropperCanvas().getBoundingClientRect();
        const imageRect = this.cropper.getCropperImage().getBoundingClientRect();
        const originX = pageX === undefined ? canvasRect.width / 2 : pageX - window.scrollX - canvasRect.left;
        const originY = pageY === undefined ? canvasRect.height / 2 : pageY - window.scrollY - canvasRect.top;

        const factor = Math.max(ratio < 0 ? 1 / (1 - ratio) : 1 + ratio, canvasRect.width / imageRect.width);
        this.placeImage(
            originX - (originX - (imageRect.left - canvasRect.left)) * factor,
            originY - (originY - (imageRect.top - canvasRect.top)) * factor,
            factor,
        );
        this.scheduleOutput();
    },

    panImage(deltaX, deltaY) {
        const canvasRect = this.cropper.getCropperCanvas().getBoundingClientRect();
        const imageRect = this.cropper.getCropperImage().getBoundingClientRect();
        this.placeImage(imageRect.left - canvasRect.left + deltaX, imageRect.top - canvasRect.top + deltaY);
    },

    // The position is relative to the canvas and limited so that the image always covers the canvas.
    placeImage(left, top, factor = 1) {
        const image = this.cropper.getCropperImage();
        const canvasRect = this.cropper.getCropperCanvas().getBoundingClientRect();
        const imageRect = image.getBoundingClientRect();
        const width = imageRect.width * factor;
        const height = imageRect.height * factor;
        const limitedLeft = Math.min(0, Math.max(canvasRect.width - width, left));
        const limitedTop = Math.min(0, Math.max(canvasRect.height - height, top));

        // The image is scaled around its center.
        const [scale, , , , x, y] = image.$getTransform();
        image.$setTransform(
            scale * factor, 0, 0, scale * factor,
            x + limitedLeft - (imageRect.left - canvasRect.left) + (width - imageRect.width) / 2,
            y + limitedTop - (imageRect.top - canvasRect.top) + (height - imageRect.height) / 2,
        );
    },

    // Cropper emits "change" before it applies the change.
    scheduleOutput() {
        cancelAnimationFrame(this.pendingOutput);
        this.pendingOutput = requestAnimationFrame(() => this.updateOutput());
    },

    // Selection.$toCanvas() is asynchronous, which is too late when the form is submitted.
    updateOutput() {
        const selection = this.cropper?.getCropperSelection();
        if (!selection?.width || !selection.height) return;

        const canvasRect = this.cropper.getCropperCanvas().getBoundingClientRect();
        const imageRect = this.cropper.getCropperImage().getBoundingClientRect();
        const scale = imageRect.width / this.source.naturalWidth;

        const canvas = document.createElement('canvas');
        canvas.width = this.outputWidth;
        canvas.height = this.outputHeight;
        const context = canvas.getContext('2d');
        context.imageSmoothingQuality = 'high';
        context.drawImage(
            this.source,
            (selection.x + canvasRect.left - imageRect.left) / scale,
            (selection.y + canvasRect.top - imageRect.top) / scale,
            selection.width / scale,
            selection.height / scale,
            0, 0, canvas.width, canvas.height,
        );

        this.output.value = canvas.toDataURL('image/jpeg', 0.9);
        this.preview.src = this.output.value;
    },
};
