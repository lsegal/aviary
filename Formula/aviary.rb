# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.47'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.47/aviary_v1.0.47_darwin_arm64.tar.gz'
      sha256 '520f8cd02baee78822b8558dfe7d668136858ba191b2f9a8ddd80540b5862eed'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.47/aviary_v1.0.47_darwin_amd64.tar.gz'
      sha256 '9c3d4c8220e010d6df8466bc137244ba12c8c784514b3477e70dc196c09d09da'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.47/aviary_v1.0.47_linux_arm64.tar.gz'
      sha256 '5f985cc2d24eb74b8c17ee77d10a21d19bcbe2ebf822ff9aa2c4088ea91bc296'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.47/aviary_v1.0.47_linux_amd64.tar.gz'
      sha256 '3a640de24efea0cc7005b8cd8ce6bceba80c5cb91ef9f70da221762c6cc7ba20'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
