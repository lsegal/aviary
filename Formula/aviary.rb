# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.365'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.365/aviary_v1.0.365_darwin_arm64.tar.gz'
      sha256 '1cfe1d687cbf658316e7bb57c03ccdcad1fe4a9dfcb0321121a6a1b34de16865'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.365/aviary_v1.0.365_darwin_amd64.tar.gz'
      sha256 'aef74afd43596af0628d607edf1329cf84b5050143fe39c21b8041fed1d96d0f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.365/aviary_v1.0.365_linux_arm64.tar.gz'
      sha256 'b38aba3c9fe66b602ce9ecf0970ba6cf7992a26ba4db013ea1985d28c9efcfa8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.365/aviary_v1.0.365_linux_amd64.tar.gz'
      sha256 '59003e4b46e555d3351d5f78f67a213f34f562d93a32f533f00a05acab82c230'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
