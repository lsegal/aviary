# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.33'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.33/aviary_v1.0.33_darwin_arm64.tar.gz'
      sha256 '57c6c023b19f1fd64aa3b79556f71983a3d256f00d66c282293a9d382735af5a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.33/aviary_v1.0.33_darwin_amd64.tar.gz'
      sha256 '23dea9e6d59b9b1b5a4619c75f6370c1d9a38c490513ea2b3dac452876b958fd'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.33/aviary_v1.0.33_linux_arm64.tar.gz'
      sha256 'c6fecf29029ea45838f5d99218be485d6bbb97ec273f7fa698cf86ec12f204ca'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.33/aviary_v1.0.33_linux_amd64.tar.gz'
      sha256 '0c2157f6e753f8833b71eaa4d4a3e432ba411b1ff0f3c1dbbf0da1f4efed4c71'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
