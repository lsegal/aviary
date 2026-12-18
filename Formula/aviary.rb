# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.211'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.211/aviary_v1.0.211_darwin_arm64.tar.gz'
      sha256 'e1610e32edeced93e714cbb49ae41d5013a02800396987a27067ffdf409e2857'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.211/aviary_v1.0.211_darwin_amd64.tar.gz'
      sha256 'f263e298aa8d95d0015e9f66a55a7af137cb685e3e1064f9b981e97ecfa8ac64'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.211/aviary_v1.0.211_linux_arm64.tar.gz'
      sha256 'aa1491fe50d16599f9e22af8d483dc3b9ec86279e444c6f91912b574ea1e5421'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.211/aviary_v1.0.211_linux_amd64.tar.gz'
      sha256 'dd9ce20a7e98931bf989238296add2e9541bd22bf0b6d3f063965c6416596da4'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
