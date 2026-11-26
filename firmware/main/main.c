// Live wiring test: runs forever and reports every second, so you see/hear the moment
// each part is wired right — no reset needed.
//   - Log line every second: OLED state, buzzer tick, BOOT button.
//   - OLED (SSD1306 128x64, I2C 0x3C/0x3D): probed every second until it answers, then
//     shows "Hello world!" and a seconds counter; if it drops out, it goes back to probing.
//   - Buzzer: short tick every 2 s, long beep on each BOOT press.
//   - On-board LED (GPIO2, if the board has one): blinks once per second.
//
// Wiring (ESP32 DevKit V1):
//   OLED    SDA -> D21, SCK -> D22, VDD -> 3V3, GND -> GND
//   Buzzer  + -> D23, - -> GND
//   Button  the board's BOOT button (GPIO0). EN is chip reset: firmware can't read it.

#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include "driver/gpio.h"
#include "driver/i2c_master.h"
#include "driver/ledc.h"
#include "esp_lcd_panel_io.h"
#include "esp_lcd_panel_ops.h"
#include "esp_lcd_panel_vendor.h"
#include "esp_log.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"

static const char *TAG = "collector";

#define PIN_SDA 21
#define PIN_SCL 22
#define PIN_BUZZER 23
#define PIN_BUTTON 0 // BOOT
#define PIN_LED 2

#define OLED_W 128
#define OLED_H 64

#define BEEP_HZ 2000
#define TICK_MS 40
#define BEEP_MS 150

// ── display ─────────────────────────────────────────────────────────────────────

// 5x7 glyphs, one byte per column, bit 0 = top row. Only what we print.
static const struct {
    char c;
    uint8_t col[5];
} FONT[] = {
    {' ', {0x00, 0x00, 0x00, 0x00, 0x00}}, {'!', {0x00, 0x00, 0x5F, 0x00, 0x00}},
    {'0', {0x3E, 0x51, 0x49, 0x45, 0x3E}}, {'1', {0x00, 0x42, 0x7F, 0x40, 0x00}},
    {'2', {0x42, 0x61, 0x51, 0x49, 0x46}}, {'3', {0x21, 0x41, 0x45, 0x4B, 0x31}},
    {'4', {0x18, 0x14, 0x12, 0x7F, 0x10}}, {'5', {0x27, 0x45, 0x45, 0x45, 0x39}},
    {'6', {0x3C, 0x4A, 0x49, 0x49, 0x30}}, {'7', {0x01, 0x71, 0x09, 0x05, 0x03}},
    {'8', {0x36, 0x49, 0x49, 0x49, 0x36}}, {'9', {0x06, 0x49, 0x49, 0x29, 0x1E}},
    {'H', {0x7F, 0x08, 0x08, 0x08, 0x7F}}, {'d', {0x38, 0x44, 0x44, 0x48, 0x7F}},
    {'e', {0x38, 0x54, 0x54, 0x54, 0x18}}, {'l', {0x00, 0x41, 0x7F, 0x40, 0x00}},
    {'o', {0x38, 0x44, 0x44, 0x44, 0x38}}, {'r', {0x7C, 0x08, 0x04, 0x04, 0x08}},
    {'s', {0x48, 0x54, 0x54, 0x54, 0x20}}, {'w', {0x3C, 0x40, 0x30, 0x40, 0x3C}},
};

// SSD1306 GDDRAM layout: 8 pages of 128 bytes, each byte is a vertical strip of 8 pixels.
static uint8_t fb[OLED_W * OLED_H / 8];

static i2c_master_bus_handle_t bus;
static esp_lcd_panel_io_handle_t io;
static esp_lcd_panel_handle_t panel;
static uint16_t oled_addr;

static void set_pixel(int x, int y)
{
    if (x < 0 || x >= OLED_W || y < 0 || y >= OLED_H) return;
    fb[(y / 8) * OLED_W + x] |= 1 << (y % 8);
}

static const uint8_t *glyph(char c)
{
    for (size_t i = 0; i < sizeof(FONT) / sizeof(FONT[0]); i++)
        if (FONT[i].c == c) return FONT[i].col;
    return FONT[0].col;
}

// Draws text scaled by `s`; each character takes 6*s px (5 + 1 gap). Centered horizontally.
static void draw_text_centered(const char *text, int y, int s)
{
    int x = (OLED_W - (int)strlen(text) * 6 * s) / 2;
    for (; *text; text++, x += 6 * s) {
        const uint8_t *g = glyph(*text);
        for (int cx = 0; cx < 5; cx++)
            for (int cy = 0; cy < 7; cy++)
                if (g[cx] & (1 << cy))
                    for (int dx = 0; dx < s; dx++)
                        for (int dy = 0; dy < s; dy++) set_pixel(x + cx * s + dx, y + cy * s + dy);
    }
}

// Probes the whole bus. Returns the OLED address (0x3C/0x3D) or 0; `msg` says what it saw.
static uint16_t scan(char *msg, size_t len)
{
    uint16_t found = 0;
    int n = 0;
    char list[48] = "";
    for (uint16_t a = 0x08; a < 0x78; a++) {
        esp_err_t r = i2c_master_probe(bus, a, 20);
        if (r == ESP_OK) {
            n++;
            if (!found && (a == 0x3C || a == 0x3D)) found = a;
            size_t l = strlen(list);
            if (l + 6 < sizeof(list)) snprintf(list + l, sizeof(list) - l, " 0x%02X", a);
        } else if (r != ESP_ERR_NOT_FOUND) {
            snprintf(msg, len, "I2C bus error %s (SDA/SCK held low or shorted?)", esp_err_to_name(r));
            i2c_master_bus_reset(bus);
            return 0;
        }
    }
    if (found)
        snprintf(msg, len, "found at 0x%02X", found);
    else if (n)
        snprintf(msg, len, "not found; other device(s):%s", list);
    else
        snprintf(msg, len, "not found (0 devices) - check VDD->3V3, GND->GND, SDA->D21, SCK->D22");
    return found;
}

static void oled_close(void)
{
    if (panel) esp_lcd_panel_del(panel);
    if (io) esp_lcd_panel_io_del(io);
    panel = NULL;
    io = NULL;
    oled_addr = 0;
}

static esp_err_t oled_open(uint16_t addr)
{
    esp_lcd_panel_io_i2c_config_t io_cfg = {
        .dev_addr = addr,
        .scl_speed_hz = 400 * 1000,
        .control_phase_bytes = 1,
        .lcd_cmd_bits = 8,
        .lcd_param_bits = 8,
        .dc_bit_offset = 6,
    };
    esp_lcd_panel_ssd1306_config_t ssd_cfg = {.height = OLED_H};
    esp_lcd_panel_dev_config_t panel_cfg = {
        .bits_per_pixel = 1,
        .reset_gpio_num = -1,
        .vendor_config = &ssd_cfg,
    };
    esp_err_t err = esp_lcd_new_panel_io_i2c(bus, &io_cfg, &io);
    if (err == ESP_OK) err = esp_lcd_new_panel_ssd1306(io, &panel_cfg, &panel);
    if (err == ESP_OK) err = esp_lcd_panel_reset(panel);
    if (err == ESP_OK) err = esp_lcd_panel_init(panel);
    if (err == ESP_OK) err = esp_lcd_panel_disp_on_off(panel, true);
    if (err != ESP_OK) {
        oled_close();
        return err;
    }
    oled_addr = addr;
    return ESP_OK;
}

static esp_err_t oled_show(int secs)
{
    char up[16];
    snprintf(up, sizeof(up), "%ds", secs);
    memset(fb, 0, sizeof(fb));
    draw_text_centered("Hello", 6, 2);
    draw_text_centered("world!", 28, 2);
    draw_text_centered(up, 54, 1);
    return esp_lcd_panel_draw_bitmap(panel, 0, 0, OLED_W, OLED_H, fb);
}

// ── buzzer ──────────────────────────────────────────────────────────────────────

static void buzzer_init(void)
{
    ledc_timer_config_t timer = {
        .speed_mode = LEDC_LOW_SPEED_MODE,
        .timer_num = LEDC_TIMER_0,
        .duty_resolution = LEDC_TIMER_10_BIT,
        .freq_hz = BEEP_HZ,
        .clk_cfg = LEDC_AUTO_CLK,
    };
    ESP_ERROR_CHECK(ledc_timer_config(&timer));
    ledc_channel_config_t ch = {
        .speed_mode = LEDC_LOW_SPEED_MODE,
        .channel = LEDC_CHANNEL_0,
        .timer_sel = LEDC_TIMER_0,
        .gpio_num = PIN_BUZZER,
        .duty = 0,
    };
    ESP_ERROR_CHECK(ledc_channel_config(&ch));
}

static void tone(int ms)
{
    ledc_set_duty(LEDC_LOW_SPEED_MODE, LEDC_CHANNEL_0, 512); // 50% of 10 bits
    ledc_update_duty(LEDC_LOW_SPEED_MODE, LEDC_CHANNEL_0);
    vTaskDelay(pdMS_TO_TICKS(ms));
    ledc_set_duty(LEDC_LOW_SPEED_MODE, LEDC_CHANNEL_0, 0);
    ledc_update_duty(LEDC_LOW_SPEED_MODE, LEDC_CHANNEL_0);
}

// ── main ────────────────────────────────────────────────────────────────────────

void app_main(void)
{
    i2c_master_bus_config_t bus_cfg = {
        .clk_source = I2C_CLK_SRC_DEFAULT,
        .glitch_ignore_cnt = 7,
        .i2c_port = I2C_NUM_0,
        .sda_io_num = PIN_SDA,
        .scl_io_num = PIN_SCL,
        .flags.enable_internal_pullup = true,
    };
    ESP_ERROR_CHECK(i2c_new_master_bus(&bus_cfg, &bus));
    buzzer_init();
    gpio_config_t btn = {.pin_bit_mask = 1ULL << PIN_BUTTON, .mode = GPIO_MODE_INPUT, .pull_up_en = GPIO_PULLUP_ENABLE};
    ESP_ERROR_CHECK(gpio_config(&btn));
    gpio_config_t led = {.pin_bit_mask = 1ULL << PIN_LED, .mode = GPIO_MODE_OUTPUT};
    ESP_ERROR_CHECK(gpio_config(&led));

    ESP_LOGI(TAG, "wiring test: status every second, buzzer ticks every 2 s, press BOOT to beep");
    TickType_t next = xTaskGetTickCount();
    bool led_on = false, was_pressed = false;
    int low_ms = 0;
    for (;;) {
        bool low = gpio_get_level(PIN_BUTTON) == 0;
        low_ms = low ? low_ms + 10 : 0;
        bool pressed = low_ms >= 30; // 30 ms debounce
        if (pressed && !was_pressed) {
            ESP_LOGI(TAG, "BOOT pressed -> beep");
            tone(BEEP_MS);
        }
        was_pressed = low && (pressed || was_pressed);

        if ((int32_t)(xTaskGetTickCount() - next) >= 0) {
            next += pdMS_TO_TICKS(1000);
            int secs = (int)(pdTICKS_TO_MS(xTaskGetTickCount()) / 1000);
            gpio_set_level(PIN_LED, led_on = !led_on);

            char oled[96];
            if (!panel) {
                uint16_t a = scan(oled, sizeof(oled));
                if (a) {
                    esp_err_t err = oled_open(a);
                    if (err != ESP_OK) snprintf(oled, sizeof(oled), "answers at 0x%02X but init failed: %s", a, esp_err_to_name(err));
                }
            }
            if (panel) {
                if (oled_show(secs) == ESP_OK) {
                    snprintf(oled, sizeof(oled), "OK at 0x%02X, showing Hello world!", oled_addr);
                } else {
                    snprintf(oled, sizeof(oled), "lost (was at 0x%02X), probing again", oled_addr);
                    oled_close();
                }
            }

            bool tick = secs % 2 == 0;
            ESP_LOGI(TAG, "[%3ds] OLED: %s | buzzer: %s | BOOT: %s", secs, oled, tick ? "tick" : "-", low ? "down" : "up");
            if (tick) tone(TICK_MS);
        }
        vTaskDelay(pdMS_TO_TICKS(10));
    }
}
