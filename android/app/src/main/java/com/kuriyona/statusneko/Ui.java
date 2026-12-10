package com.kuriyona.statusneko;

import android.content.Context;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.TextView;

import com.google.android.material.button.MaterialButton;
import com.google.android.material.card.MaterialCardView;
import com.google.android.material.color.MaterialColors;
import com.google.android.material.textfield.TextInputEditText;
import com.google.android.material.textfield.TextInputLayout;

/** Plain-View building blocks shared by the three pages. */
final class Ui {

    private Ui() {
    }

    static int dp(Context context, int value) {
        return Math.round(value * context.getResources().getDisplayMetrics().density);
    }

    static int color(Context context, int attr) {
        return MaterialColors.getColor(context, attr, 0);
    }

    static TextView text(Context context, CharSequence text, int styleRes) {
        TextView view = new TextView(context, null, 0, styleRes);
        view.setText(text);
        return view;
    }

    static TextView muted(Context context, CharSequence text, int styleRes) {
        TextView view = text(context, text, styleRes);
        view.setTextColor(color(context,
                com.google.android.material.R.attr.colorOnSurfaceVariant));
        return view;
    }

    /** Card with surface-container background; returns its vertical content. */
    static LinearLayout card(Context context, LinearLayout root) {
        MaterialCardView card = new MaterialCardView(context);
        card.setCardBackgroundColor(
                color(context, com.google.android.material.R.attr.colorSurfaceContainerHigh));
        card.setRadius(dp(context, 20));
        card.setCardElevation(0);
        card.setStrokeWidth(0);
        LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        params.bottomMargin = dp(context, 12);
        root.addView(card, params);

        LinearLayout content = new LinearLayout(context);
        content.setOrientation(LinearLayout.VERTICAL);
        int pad = dp(context, 16);
        content.setPadding(pad, pad, pad, pad);
        card.addView(content);
        return content;
    }

    static void sectionTitle(Context context, LinearLayout content,
                             String title, String subtitle) {
        content.addView(text(context, title,
                com.google.android.material.R.style.TextAppearance_Material3_TitleLarge));
        if (subtitle != null) {
            TextView subtitleView = muted(context, subtitle,
                    com.google.android.material.R.style.TextAppearance_Material3_BodySmall);
            subtitleView.setPadding(0, dp(context, 2), 0, dp(context, 8));
            content.addView(subtitleView);
        }
    }

    /** Label/value row; returns the value view. */
    static TextView valueRow(Context context, LinearLayout parent, String label) {
        LinearLayout row = new LinearLayout(context);
        row.setOrientation(LinearLayout.HORIZONTAL);
        row.setGravity(Gravity.CENTER_VERTICAL);
        row.setPadding(0, dp(context, 6), 0, dp(context, 6));

        TextView name = muted(context, label,
                com.google.android.material.R.style.TextAppearance_Material3_BodyLarge);
        row.addView(name, new LinearLayout.LayoutParams(
                0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f));

        TextView value = text(context, "--",
                com.google.android.material.R.style.TextAppearance_Material3_TitleMedium);
        value.setGravity(Gravity.END);
        row.addView(value);
        parent.addView(row);
        return value;
    }

    /** Outlined box input; the hint floats above the text instead of stacking. */
    static EditText input(Context context, LinearLayout parent,
                          String label, String value, int inputType) {
        TextInputLayout box = new TextInputLayout(context);
        box.setHint(label);
        box.setBoxBackgroundMode(TextInputLayout.BOX_BACKGROUND_OUTLINE);
        if ((inputType & InputType.TYPE_TEXT_VARIATION_PASSWORD)
                == InputType.TYPE_TEXT_VARIATION_PASSWORD) {
            box.setEndIconMode(TextInputLayout.END_ICON_PASSWORD_TOGGLE);
        }
        EditText input = new TextInputEditText(box.getContext());
        input.setText(value == null ? "" : value);
        input.setInputType(inputType);
        input.setSingleLine(true);
        box.addView(input);
        parent.addView(box, topSpacing(context));
        return input;
    }

    static LinearLayout.LayoutParams topSpacing(Context context) {
        LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        params.topMargin = dp(context, 12);
        return params;
    }

    static MaterialButton outlined(Context context, String label) {
        MaterialButton button = new MaterialButton(context, null,
                com.google.android.material.R.attr.materialButtonOutlinedStyle);
        button.setText(label);
        return button;
    }

    static MaterialButton textButton(Context context, String label) {
        MaterialButton button = new MaterialButton(context, null,
                android.R.attr.borderlessButtonStyle);
        button.setText(label);
        return button;
    }

    static View divider(Context context) {
        View divider = new View(context);
        divider.setBackgroundColor(
                color(context, com.google.android.material.R.attr.colorOutlineVariant));
        return divider;
    }
}
