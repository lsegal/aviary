# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.300'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.300/aviary_v1.0.300_darwin_arm64.tar.gz'
      sha256 'd27849f83d395fd6abc7a90e6f2469b3e66e332a6fd920a06985eabc780cf381'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.300/aviary_v1.0.300_darwin_amd64.tar.gz'
      sha256 'b5eb1cab8eb2283ef5a8cfbf4c6e6c4214bcb5aba1f014914e6a3a79009ea416'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.300/aviary_v1.0.300_linux_arm64.tar.gz'
      sha256 'bfc4f16a9ecb7dd660fabc06dbd95ac6a9cab382054ee76f471ed842301611bb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.300/aviary_v1.0.300_linux_amd64.tar.gz'
      sha256 'c14145e75b3d2d5daf8287c92f02b0ba5ff4ccff0ad089034e76ae877dc8a6d2'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
