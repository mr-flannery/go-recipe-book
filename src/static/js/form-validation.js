const FormValidation = {
    customValidators: {},

    addValidator(fieldId, validatorFn) {
        this.customValidators[fieldId] = validatorFn;
    },

    init(formSelector) {
        const form = document.querySelector(formSelector);
        if (!form) return;

        form.setAttribute('novalidate', '');

        form.addEventListener('submit', (e) => {
            this.clearErrors(form);

            if (!this.validateForm(form)) {
                e.preventDefault();
                e.stopPropagation();
                return;
            }

            if (form.dataset.submitting) {
                e.preventDefault();
                return;
            }
            if (!e.defaultPrevented) {
                this.lockSubmit(form);
            }
        });

        // The browser may restore the locked page when navigating back.
        window.addEventListener('pageshow', () => this.unlockSubmit(form));

        form.querySelectorAll('input, textarea, select').forEach(field => {
            field.addEventListener('blur', () => {
                if (field.classList.contains('invalid')) {
                    this.validateField(field);
                }
            });

            field.addEventListener('input', () => {
                if (field.classList.contains('invalid')) {
                    this.validateField(field);
                }
            });
        });
    },

    getSubmitButtons(form) {
        return Array.from(form.elements).filter(el => el.type === 'submit');
    },

    lockSubmit(form) {
        form.dataset.submitting = 'true';
        this.getSubmitButtons(form).forEach(button => {
            button.disabled = true;
            button.setAttribute('aria-busy', 'true');
        });
        // Keeps the input usable if the request is cancelled or never answered.
        setTimeout(() => this.unlockSubmit(form), 30000);
    },

    unlockSubmit(form) {
        delete form.dataset.submitting;
        this.getSubmitButtons(form).forEach(button => {
            button.disabled = false;
            button.removeAttribute('aria-busy');
        });
    },

    validateForm(form) {
        let isValid = true;
        const fields = form.querySelectorAll('input, textarea, select');

        fields.forEach(field => {
            if (!this.validateField(field)) {
                isValid = false;
            }
        });

        if (!isValid) {
            const firstError = form.querySelector('.form-group.has-error');
            if (firstError) {
                firstError.scrollIntoView({ behavior: 'smooth', block: 'center' });
            }
        }

        return isValid;
    },

    validateField(field) {
        const formGroup = field.closest('.form-group');
        if (!formGroup) return true;

        this.clearFieldError(formGroup, field);

        if (!field.checkValidity()) {
            this.showFieldError(formGroup, field, this.getErrorMessage(field));
            return false;
        }

        const customValidator = this.customValidators[field.id];
        if (customValidator) {
            const error = customValidator(field);
            if (error) {
                this.showFieldError(formGroup, field, error);
                return false;
            }
        }

        return true;
    },

    getErrorMessage(field) {
        const validity = field.validity;
        const fieldName = this.getFieldName(field);
        const values = { field: fieldName, lowercaseField: fieldName.toLowerCase() };
        const message = (name, limit) =>
            window.formValidationMessages[name].replace(/\{(\w+)\}/g, (_, key) => ({ ...values, limit })[key]);

        if (validity.valueMissing) {
            return message('required');
        }
        if (validity.typeMismatch) {
            if (field.type === 'email') {
                return message('invalidEmail');
            }
            if (field.type === 'url') {
                return message('invalidURL');
            }
            return message('invalid');
        }
        if (validity.tooShort) {
            return message('tooShort', field.minLength);
        }
        if (validity.tooLong) {
            return message('tooLong', field.maxLength);
        }
        if (validity.rangeUnderflow) {
            return message('tooSmall', field.min);
        }
        if (validity.rangeOverflow) {
            return message('tooLarge', field.max);
        }
        if (validity.patternMismatch) {
            return field.title || message('invalid');
        }

        return message('invalid');
    },

    getFieldName(field) {
        const label = field.closest('.form-group')?.querySelector('label');
        if (label) {
            return label.textContent.replace(/\s*\*\s*$/, '').trim();
        }
        return field.name || field.id || window.formValidationMessages.unnamedField;
    },

    showFieldError(formGroup, field, message) {
        formGroup.classList.add('has-error');
        field.classList.add('invalid');

        let errorEl = formGroup.querySelector('.field-error');
        if (!errorEl) {
            errorEl = document.createElement('div');
            errorEl.className = 'field-error';
            const input = formGroup.querySelector('input, textarea, select, .toastui-editor-defaultUI');
            if (input) {
                input.parentNode.insertBefore(errorEl, input.nextSibling);
            } else {
                formGroup.appendChild(errorEl);
            }
        }

        errorEl.textContent = message;
        errorEl.classList.add('visible');
    },

    clearFieldError(formGroup, field) {
        formGroup.classList.remove('has-error');
        field.classList.remove('invalid');

        const errorEl = formGroup.querySelector('.field-error');
        if (errorEl) {
            errorEl.classList.remove('visible');
        }
    },

    clearErrors(form) {
        form.querySelectorAll('.form-group.has-error').forEach(group => {
            group.classList.remove('has-error');
        });
        form.querySelectorAll('.invalid').forEach(field => {
            field.classList.remove('invalid');
        });
        form.querySelectorAll('.field-error.visible').forEach(error => {
            error.classList.remove('visible');
        });
    }
};
