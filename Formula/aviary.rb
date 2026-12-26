# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.319'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.319/aviary_v1.0.319_darwin_arm64.tar.gz'
      sha256 '8d98f7c9dda3f79c34419e46861c6047969071b12a620147a1753058f263ed2b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.319/aviary_v1.0.319_darwin_amd64.tar.gz'
      sha256 'abe191ef40e750ebb8e997b20241ed4c2d784e80eeb0cb9c13572e1140e5ec71'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.319/aviary_v1.0.319_linux_arm64.tar.gz'
      sha256 '692479f8050a07b16e50582d106d6d01aa40cb94c35b20877db00659d1006cd0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.319/aviary_v1.0.319_linux_amd64.tar.gz'
      sha256 'f2fc4ac7e2c981b1039b5377cbdb02abd81bb45bc165566bc34c764b4a0907e4'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
