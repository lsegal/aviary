# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.250'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.250/aviary_v1.0.250_darwin_arm64.tar.gz'
      sha256 '81a747f75d7918bab150e61c383c9d3d85bbe3a6f94b3f6f08f394399b02d002'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.250/aviary_v1.0.250_darwin_amd64.tar.gz'
      sha256 'bc2ab613f2197ce8c77b66a3fe128525a1ea16d50727c7238dd952e76d86c892'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.250/aviary_v1.0.250_linux_arm64.tar.gz'
      sha256 '274316d2663e236b715f2230294537f655e9119472182d4d65e078e822e56676'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.250/aviary_v1.0.250_linux_amd64.tar.gz'
      sha256 '0b523a003df9f2a85cf27755a28bd2a3f6a1568d697ed257fde30a33125e8110'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
