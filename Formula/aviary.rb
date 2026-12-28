# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.344'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.344/aviary_v1.0.344_darwin_arm64.tar.gz'
      sha256 'c14b17b3d7716817feb3c819532fc6cf005f08cb863066305acad7860431c717'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.344/aviary_v1.0.344_darwin_amd64.tar.gz'
      sha256 '171fc3c345c960850467578727fb2f961beea067228075fbafe8b29947295f41'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.344/aviary_v1.0.344_linux_arm64.tar.gz'
      sha256 'c5dd9a5dcf1586091ea567909ad4932e494be1fb337a39e22756f2400a5f753a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.344/aviary_v1.0.344_linux_amd64.tar.gz'
      sha256 '64b74fef18c665f733f274806e5ae1d3287c69bb8da69e72753fae0e95fdc952'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
