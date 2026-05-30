package com.customs.gateway.dto;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class CustomsSubmissionResponse {
    private boolean success;
    private String submissionId;
    private String customsReceiptNo;
    private String message;
    private String submittedAt;
}
