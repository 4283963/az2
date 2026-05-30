package com.customs.gateway.dto;

import lombok.Data;

import javax.validation.constraints.NotBlank;
import javax.validation.constraints.NotNull;

@Data
public class SubmissionItem {
    @NotBlank(message = "hsCode cannot be blank")
    private String hsCode;

    @NotBlank(message = "itemName cannot be blank")
    private String itemName;

    @NotNull(message = "quantity cannot be null")
    private Integer quantity;

    private String unitPrice;
    private String originCountry;
}
