# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.119'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.119/aviary_v1.0.119_darwin_arm64.tar.gz'
      sha256 '6b45b2e58160b2d18f229c15900a671d33abdbe761161826b6369821835bc156'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.119/aviary_v1.0.119_darwin_amd64.tar.gz'
      sha256 '4b25026dcefd3cf31f1f6732c2904caa6d2e2b82dff55fcdf2067f137e1adee4'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.119/aviary_v1.0.119_linux_arm64.tar.gz'
      sha256 'fee1bd6f2762bfcc4c7fac2a62c96619d73fd7a246d9d3b5a6f3d34179e22880'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.119/aviary_v1.0.119_linux_amd64.tar.gz'
      sha256 '92a8bc10baff0ef40ee2399812aeb528554783bde65fb2991e279dfbac4a6eb1'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
