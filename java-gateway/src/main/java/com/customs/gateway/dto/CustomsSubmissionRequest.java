package com.customs.gateway.dto;

import lombok.Data;

import javax.validation.Valid;
import javax.validation.constraints.NotBlank;
import javax.validation.constraints.NotEmpty;
import javax.validation.constraints.NotNull;
import java.util.List;

@Data
public class CustomsSubmissionRequest {
    @NotNull(message = "declarationId cannot be null")
    private Long declarationId;

    @NotBlank(message = "declarationNo cannot be blank")
    private String declarationNo;

    @NotBlank(message = "customsPort cannot be blank")
    private String customsPort;

    private String totalDeclaredValue;
    private String totalTax;
    private String recipientName;
    private String recipientPhone;
    private String recipientIdCard;
    private String recipientAddress;

    @NotEmpty(message = "items cannot be empty")
    @Valid
    private List<SubmissionItem> items;
}
